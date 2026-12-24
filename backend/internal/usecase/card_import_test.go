package usecase

import (
	"context"
	"errors"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"backend/internal/domain"
	"backend/internal/repository"
	"backend/internal/textdic"
)

func TestCardImportErrorKindFromSkipKind(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		kind textdic.SkipKind
		want CardImportErrorKind
	}{
		{name: "hard", kind: textdic.SkipKindHard, want: CardImportErrKindHard},
		{name: "front only", kind: textdic.SkipKindFrontOnly, want: CardImportErrKindFrontOnly},
		{name: "back only", kind: textdic.SkipKindBackOnly, want: CardImportErrKindBackOnly},
		{name: "unrecognized", kind: textdic.SkipKindUnrecognized, want: CardImportErrKindUnrecognized},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := cardImportErrorKindFromSkipKind(tc.kind)
			if err != nil || got != tc.want {
				t.Fatalf("cardImportErrorKindFromSkipKind(%d) = %q, %v; want %q, nil", tc.kind, got, err, tc.want)
			}
		})
	}
	for _, kind := range []textdic.SkipKind{textdic.SkipKind(0), textdic.SkipKind(99)} {
		got, err := cardImportErrorKindFromSkipKind(kind)
		if got != "" || err == nil || !strings.Contains(err.Error(), "unmapped textdic skip kind") {
			t.Errorf("cardImportErrorKindFromSkipKind(%d) = %q, %v; want empty kind and unmapped error", kind, got, err)
		}
	}
}

func TestCardImportErrorsFromTextdic(t *testing.T) {
	t.Parallel()
	t.Run("maps every field", func(t *testing.T) {
		t.Parallel()
		got, err := cardImportErrorsFromTextdic([]textdic.ValidationError{
			{Line: 3, Message: "m", Kind: textdic.SkipKindFrontOnly, Snippet: "s"},
		})
		want := CardImportError{Line: 3, Message: "m", Kind: CardImportErrKindFrontOnly, Snippet: "s"}
		if err != nil || len(got) != 1 || got[0] != want {
			t.Fatalf("cardImportErrorsFromTextdic = %+v, %v; want [%+v], nil", got, err, want)
		}
	})
	t.Run("unmapped kind aborts", func(t *testing.T) {
		t.Parallel()
		got, err := cardImportErrorsFromTextdic([]textdic.ValidationError{
			{Line: 1, Kind: textdic.SkipKindHard},
			{Line: 2, Kind: textdic.SkipKind(0)},
		})
		if got != nil || err == nil || !strings.Contains(err.Error(), "unmapped textdic skip kind") {
			t.Fatalf("cardImportErrorsFromTextdic = %+v, %v; want nil slice and unmapped error", got, err)
		}
	})
}

type mockDictCardRepo struct {
	inserted    int64
	updated     int64
	returnErr   error
	captured    []*domain.Card
	upsertCalls int
}

func (m *mockDictCardRepo) UpsertManyKeepPositionTx(_ context.Context, _ repository.Tx, cards []*domain.Card) (repository.UpsertManyTxResult, error) {
	m.upsertCalls++
	for _, c := range cards {
		// Later caller mutations must not affect the captured cards.
		clone := *c
		m.captured = append(m.captured, &clone)
	}
	if m.returnErr != nil {
		return repository.UpsertManyTxResult{}, m.returnErr
	}
	return repository.UpsertManyTxResult{Inserted: m.inserted, Updated: m.updated}, nil
}

type mockCardImportCardgroupRepo struct {
	findResult *domain.Cardgroup
	findErr    error
	findCalls  int
}

func (m *mockCardImportCardgroupRepo) FindByID(_ context.Context, _ domain.CardgroupID) (*domain.Cardgroup, error) {
	m.findCalls++
	return m.findResult, m.findErr
}

func ownedCardImportCardgroupRepo(ownerID string) *mockCardImportCardgroupRepo {
	return &mockCardImportCardgroupRepo{
		findResult: &domain.Cardgroup{ID: domain.CardgroupID(testCardgroupID), OwnerID: domain.UserID(ownerID)},
	}
}

func dictTxRunner() (repository.TxRunner, *int) {
	calls := 0
	sentinel := &fakeTx{}
	return func(_ context.Context, fn func(tx repository.Tx) error) error {
		calls++
		return fn(sentinel)
	}, &calls
}

// Numeric code points keep the test source ASCII as required by repository policy.
func jpRunes(n int) string {
	const hiraganaA rune = 0x3042
	out := make([]rune, n)
	for i := range out {
		out[i] = hiraganaA
	}
	return string(out)
}

func uniqueBack(suffix int) string {
	// Fullwidth digits keep the suffix inside the same DEFINITION token.
	const katakanaA rune = 0x30A2
	digits := []rune{}
	if suffix == 0 {
		digits = append(digits, 0xFF10)
	} else {
		s := suffix
		for s > 0 {
			digits = append([]rune{rune(0xFF10 + (s % 10))}, digits...)
			s /= 10
		}
	}
	return string(katakanaA) + string(digits)
}

// The textdic grammar requires an ASCII front and a Japanese-script back.
func buildPayload(t *testing.T, pairs [][2]string) ImportText {
	t.Helper()
	var b strings.Builder
	for _, p := range pairs {
		b.WriteString(p[0])
		b.WriteString(" ")
		b.WriteString(p[1])
		b.WriteString("\n")
	}
	return ImportText{Text: b.String()}
}

func learnerPreview(payload ImportText) ValidateCardImportInput {
	return ValidateCardImportInput{Payload: payload, Target: CardImportTargetCardgroup}
}

func TestCardImportUsecase_ValidateHappyPath(t *testing.T) {
	t.Parallel()

	payload := buildPayload(t, [][2]string{{"apple", jpRunes(3)}})
	uc := NewCardImportUsecase(ownedCardImportCardgroupRepo("user-1"), nil, nil)

	out, err := uc.Validate(authedCtx("user-1"), learnerPreview(payload))

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !out.Valid {
		t.Fatalf("expected Valid=true, got false: %+v", out)
	}
	if len(out.ParsedCards) != 1 {
		t.Fatalf("expected 1 parsed card, got %d", len(out.ParsedCards))
	}
	if out.ParsedCards[0].Front != "apple" || out.ParsedCards[0].Back == "" || out.ParsedCards[0].Line != 1 {
		t.Fatalf("unexpected parsed card: %+v", out.ParsedCards[0])
	}
	if len(out.Errors) != 0 {
		t.Fatalf("expected no validation errors, got %+v", out.Errors)
	}
}

func TestCardImportUsecase_ValidateRequiresAuthenticatedUser(t *testing.T) {
	t.Parallel()

	payload := buildPayload(t, [][2]string{{"apple", jpRunes(3)}})
	uc := NewCardImportUsecase(ownedCardImportCardgroupRepo("user-1"), nil, nil)

	_, err := uc.Validate(anonCtx(), learnerPreview(payload))

	assertUnauthenticated(t, err)
}

func TestCardImportUsecase_ValidateRequiresNonEmptyCallerSub(t *testing.T) {
	t.Parallel()

	uc := NewCardImportUsecase(ownedCardImportCardgroupRepo("user-1"), nil, nil)
	uc.processCardImport = func(string) ([]textdic.ParsedWord, []textdic.ValidationError) {
		t.Fatal("processCardImport should not be called for empty caller sub")
		return nil, nil
	}

	_, err := uc.Validate(authedCtx(""), learnerPreview(ImportText{Malformed: true}))

	assertUnauthenticated(t, err)
}

func TestCardImportUsecase_ValidatePayloadErrors(t *testing.T) {
	t.Parallel()

	t.Run("empty payload", func(t *testing.T) {
		t.Parallel()
		uc := NewCardImportUsecase(ownedCardImportCardgroupRepo("user-1"), nil, nil)
		_, err := uc.Validate(authedCtx("user-1"), learnerPreview(ImportText{}))
		assertValidationError(t, err, "payload", "payload must not be empty")
	})

	t.Run("bad base64", func(t *testing.T) {
		t.Parallel()
		uc := NewCardImportUsecase(ownedCardImportCardgroupRepo("user-1"), nil, nil)
		_, err := uc.Validate(authedCtx("user-1"), learnerPreview(ImportText{Malformed: true}))
		assertValidationError(t, err, "payload", "payload must be standard base64-encoded text")
	})
}

func TestCardImportUsecase_Validate_ValidWithSkippedRows(t *testing.T) {
	t.Parallel()
	uc := NewCardImportUsecase(ownedCardImportCardgroupRepo("user-1"), nil, nil)
	payload := ImportText{Text: "apple " + uniqueBack(1) + "\norphan\ncat " + uniqueBack(3)}
	out, err := uc.Validate(authedCtx("user-1"), learnerPreview(payload))
	require.NoError(t, err)
	require.True(t, out.Valid)
	require.Equal(t, []ParsedCard{{Front: "apple", Back: uniqueBack(1), Line: 1}, {Front: "cat", Back: uniqueBack(3), Line: 3}}, out.ParsedCards)
	require.Len(t, out.Errors, 1)
	require.Equal(t, CardImportErrKindFrontOnly, out.Errors[0].Kind)
	require.Equal(t, "orphan", out.Errors[0].Snippet)
	require.Equal(t, 2, out.Errors[0].Line)
}

func TestCardImportUsecase_ValidateUnmappedSkipKind(t *testing.T) {
	t.Parallel()

	uc := NewCardImportUsecase(ownedCardImportCardgroupRepo("user-1"), nil, nil)
	uc.processCardImport = func(string) ([]textdic.ParsedWord, []textdic.ValidationError) {
		return nil, []textdic.ValidationError{{Kind: textdic.SkipKind(99)}}
	}
	payload := ImportText{Text: "apple " + jpRunes(3)}

	_, err := uc.Validate(authedCtx("user-1"), learnerPreview(payload))

	assertInternalChain(t, err, "usecase: card import: unmapped textdic skip kind 99")
}

func TestCardImportUsecase_StampsClockInstant(t *testing.T) {
	t.Parallel()
	repo := &mockDictCardRepo{inserted: 2}
	tx, _ := dictTxRunner()
	uc := NewCardImportUsecase(ownedCardImportCardgroupRepo("user-1"), repo, tx)
	now := time.Date(2024, 1, 2, 3, 4, 5, 0, time.FixedZone("UTC+9", 9*60*60))
	uc.clock = fixedClock{now: now}

	out, err := uc.Import(authedCtx("user-1"), ImportCardsInput{
		CardgroupID: testCardgroupID,
		Payload:     buildPayload(t, [][2]string{{"apple", uniqueBack(1)}, {"banana", uniqueBack(2)}}),
	})
	require.NoError(t, err)
	require.Equal(t, int64(2), out.Inserted)
	require.Len(t, repo.captured, 2)
	for _, card := range repo.captured {
		require.Equal(t, now.UTC(), card.CreatedAt)
	}
}

func TestCardImportUsecase_OwnerAllInserts(t *testing.T) {
	t.Parallel()

	const n = 100
	pairs := make([][2]string, n)
	for i := 0; i < n; i++ {
		pairs[i] = [2]string{stringFront("front", i), uniqueBack(i)}
	}
	payload := buildPayload(t, pairs)

	repo := &mockDictCardRepo{inserted: n, updated: 0}
	cgRepo := ownedCardImportCardgroupRepo("user-1")
	tx, calls := dictTxRunner()
	uc := NewCardImportUsecase(cgRepo, repo, tx)

	out, err := uc.Import(authedCtx("user-1"), ImportCardsInput{
		CardgroupID: testCardgroupID,
		Payload:     payload,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out.Inserted != n {
		t.Fatalf("Inserted = %d, want %d", out.Inserted, n)
	}
	if out.Updated != 0 {
		t.Fatalf("Updated = %d, want 0", out.Updated)
	}
	if len(out.Errors) != 0 {
		t.Fatalf("expected no errors, got %+v", out.Errors)
	}
	if *calls != 1 {
		t.Fatalf("expected 1 tx invocation, got %d", *calls)
	}
	if repo.upsertCalls != 1 {
		t.Fatalf("expected 1 UpsertManyKeepPositionTx call, got %d", repo.upsertCalls)
	}
	if len(repo.captured) != n {
		t.Fatalf("expected %d captured cards, got %d", n, len(repo.captured))
	}
	if cgRepo.findCalls != 1 {
		t.Fatalf("expected 1 cardgroup ownership lookup, got %d", cgRepo.findCalls)
	}
	for i, c := range repo.captured {
		if c.CardgroupID != testCardgroupID {
			t.Fatalf("captured[%d] CardgroupID=%q, want %q", i, c.CardgroupID, testCardgroupID)
		}
	}
}

func TestCardImportUsecase_Import_KeepsPositionOfExistingCards(t *testing.T) {
	t.Parallel()
	repo := &mockDictCardRepo{updated: 2}
	tx, _ := dictTxRunner()
	uc := NewCardImportUsecase(ownedCardImportCardgroupRepo("user-1"), repo, tx)

	out, err := uc.Import(authedCtx("user-1"), ImportCardsInput{
		CardgroupID: testCardgroupID,
		Payload:     buildPayload(t, [][2]string{{"apple", uniqueBack(1)}, {"banana", uniqueBack(2)}}),
	})
	require.NoError(t, err)
	require.Empty(t, out.Errors)
	require.Zero(t, out.Inserted)
	require.Equal(t, int64(2), out.Updated)
	require.Equal(t, 1, repo.upsertCalls, "expected UpsertManyKeepPositionTx to be called once")
	require.Len(t, repo.captured, 2)
}

func TestCardImportUsecase_NonOwnerNotFound(t *testing.T) {
	t.Parallel()

	pairs := [][2]string{{"apple", jpRunes(3)}}
	payload := buildPayload(t, pairs)

	repo := &mockDictCardRepo{}
	cgRepo := ownedCardImportCardgroupRepo("owner-2")
	tx, calls := dictTxRunner()
	uc := NewCardImportUsecase(cgRepo, repo, tx)

	_, err := uc.Import(authedCtx("user-1"), ImportCardsInput{
		CardgroupID: testCardgroupID,
		Payload:     payload,
	})
	assertValidationError(t, err, "cardgroupId", "cardgroup not found")
	if cgRepo.findCalls != 1 {
		t.Fatalf("expected 1 cardgroup ownership lookup, got %d", cgRepo.findCalls)
	}
	if repo.upsertCalls != 0 {
		t.Fatalf("expected 0 repo calls on unauthorized owner, got %d", repo.upsertCalls)
	}
	if *calls != 0 {
		t.Fatalf("expected 0 tx invocations on unauthorized owner, got %d", *calls)
	}
}

func TestCardImportUsecase_MissingCardgroupBadInput(t *testing.T) {
	t.Parallel()

	payload := buildPayload(t, [][2]string{{"apple", jpRunes(3)}})
	repo := &mockDictCardRepo{}
	cgRepo := &mockCardImportCardgroupRepo{findErr: repository.ErrNotFound}
	tx, calls := dictTxRunner()
	uc := NewCardImportUsecase(cgRepo, repo, tx)

	_, err := uc.Import(authedCtx("user-1"), ImportCardsInput{
		CardgroupID: testCardgroupID,
		Payload:     payload,
	})

	assertValidationError(t, err, "cardgroupId", "cardgroup not found")
	if cgRepo.findCalls != 1 {
		t.Fatalf("expected 1 cardgroup lookup, got %d", cgRepo.findCalls)
	}
	if repo.upsertCalls != 0 {
		t.Fatalf("expected 0 repo calls for missing cardgroup, got %d", repo.upsertCalls)
	}
	if *calls != 0 {
		t.Fatalf("expected 0 tx invocations for missing cardgroup, got %d", *calls)
	}
}

func TestCardImportUsecase_AnonymousUnauthenticated(t *testing.T) {
	t.Parallel()

	pairs := [][2]string{{"apple", jpRunes(3)}}
	payload := buildPayload(t, pairs)

	repo := &mockDictCardRepo{}
	cgRepo := ownedCardImportCardgroupRepo("user-1")
	tx, _ := dictTxRunner()
	uc := NewCardImportUsecase(cgRepo, repo, tx)

	_, err := uc.Import(anonCtx(), ImportCardsInput{
		CardgroupID: testCardgroupID,
		Payload:     payload,
	})
	assertUnauthenticated(t, err)
	if cgRepo.findCalls != 0 {
		t.Fatalf("expected 0 cardgroup lookups on anonymous, got %d", cgRepo.findCalls)
	}
}

func TestCardImportUsecase_EmptyCallerSubUnauthenticated(t *testing.T) {
	t.Parallel()

	repo := &mockDictCardRepo{}
	cgRepo := ownedCardImportCardgroupRepo("user-1")
	tx, calls := dictTxRunner()
	uc := NewCardImportUsecase(cgRepo, repo, tx)

	_, err := uc.Import(authedCtx(""), ImportCardsInput{
		CardgroupID: testCardgroupID,
		Payload:     ImportText{Malformed: true},
	})

	assertUnauthenticated(t, err)
	if cgRepo.findCalls != 0 {
		t.Fatalf("expected 0 cardgroup lookups on empty caller sub, got %d", cgRepo.findCalls)
	}
	if repo.upsertCalls != 0 {
		t.Fatalf("expected 0 repo calls on empty caller sub, got %d", repo.upsertCalls)
	}
	if *calls != 0 {
		t.Fatalf("expected 0 tx invocations on empty caller sub, got %d", *calls)
	}
}

// Empty backs cause parse errors and would not count toward the parsed row cap.
func TestCardImportUsecase_PayloadOverCapBadInput(t *testing.T) {
	t.Parallel()

	const n = cardImportParsedRowCap + 1
	pairs := make([][2]string, n)
	for i := 0; i < n; i++ {
		pairs[i] = [2]string{stringFront("front", i), uniqueBack(i)}
	}
	payload := buildPayload(t, pairs)

	repo := &mockDictCardRepo{}
	tx, calls := dictTxRunner()
	uc := NewCardImportUsecase(ownedCardImportCardgroupRepo("user-1"), repo, tx)

	_, err := uc.Import(authedCtx("user-1"), ImportCardsInput{
		CardgroupID: testCardgroupID,
		Payload:     payload,
	})
	assertValidationError(t, err, "payload", "")
	if repo.upsertCalls != 0 {
		t.Fatalf("expected 0 repo calls on over-cap payload, got %d", repo.upsertCalls)
	}
	if *calls != 0 {
		t.Fatalf("expected 0 tx invocations on over-cap payload, got %d", *calls)
	}
}

func TestCardImportUsecase_BadRowsSurfaceAsErrors(t *testing.T) {
	t.Parallel()

	var b strings.Builder
	b.WriteString("apple ")
	b.WriteString(uniqueBack(1))
	b.WriteString("\n")
	b.WriteString("@\n")
	b.WriteString("dog ")
	b.WriteString(uniqueBack(2))
	b.WriteString("\n")
	b.WriteString("@\n")
	b.WriteString("cat ")
	b.WriteString(uniqueBack(3))
	b.WriteString("\n")
	payload := ImportText{Text: b.String()}

	repo := &mockDictCardRepo{inserted: 3}
	tx, _ := dictTxRunner()
	uc := NewCardImportUsecase(ownedCardImportCardgroupRepo("user-1"), repo, tx)

	out, err := uc.Import(authedCtx("user-1"), ImportCardsInput{
		CardgroupID: testCardgroupID,
		Payload:     payload,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out.Inserted != 3 {
		t.Fatalf("Inserted = %d, want 3", out.Inserted)
	}
	if out.Updated != 0 {
		t.Fatalf("Updated = %d, want 0", out.Updated)
	}
	if len(out.Errors) != 2 {
		t.Fatalf("expected exactly 2 parse errors, got %d: %+v", len(out.Errors), out.Errors)
	}
	for i, e := range out.Errors {
		if e.Front != "" {
			t.Fatalf("lexer-error Errors[%d].Front = %q, want empty", i, e.Front)
		}
		if e.Back != "" {
			t.Fatalf("lexer-error Errors[%d].Back = %q, want empty", i, e.Back)
		}
	}
	if repo.upsertCalls != 1 {
		t.Fatalf("expected 1 UpsertManyKeepPositionTx call, got %d", repo.upsertCalls)
	}
	if len(repo.captured) != 3 {
		t.Fatalf("expected 3 captured cards, got %d", len(repo.captured))
	}
}

func TestCardImportUsecase_ValidateAndImportSkipInvalidRows(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("a", domain.CardTextMax+1)
	for _, tc := range []struct {
		name, front, back, message string
		stub                       bool
	}{
		{"NUL", "dog", uniqueBack(2) + "\x00bad", "back contains a character that cannot be saved", false},
		{"invisible", "\u200b\ufeff", uniqueBack(2), "front is required", true},
		{"long front", long, uniqueBack(2), "front must be at most 500 characters", false},
		{"long back", "dog", jpRunes(domain.CardTextMax + 1), "back must be at most 500 characters", false},
		{"both long", long, jpRunes(domain.CardTextMax + 1), "front must be at most 500 characters", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &mockDictCardRepo{inserted: 2}
			tx, _ := dictTxRunner()
			uc := NewCardImportUsecase(ownedCardImportCardgroupRepo("user-1"), repo, tx)
			payload := buildPayload(t, [][2]string{{"apple", uniqueBack(1)}, {tc.front, tc.back}, {"cat", uniqueBack(3)}})
			if tc.stub {
				// The lexer requires a visible first character.
				uc.processCardImport = func(string) ([]textdic.ParsedWord, []textdic.ValidationError) {
					return []textdic.ParsedWord{{Line: 1, Front: "apple", Back: uniqueBack(1)}, {Line: 2, Front: tc.front, Back: tc.back}, {Line: 3, Front: "cat", Back: uniqueBack(3)}}, nil
				}
			}
			ctx := authedCtx("user-1")
			preview, err := uc.Validate(ctx, learnerPreview(payload))
			require.NoError(t, err)
			require.True(t, preview.Valid)
			require.Equal(t, []ParsedCard{{Front: "apple", Back: uniqueBack(1), Line: 1}, {Front: "cat", Back: uniqueBack(3), Line: 3}}, preview.ParsedCards)
			require.Equal(t, []CardImportError{{Line: 2, Kind: CardImportErrKindInvalidRow, Front: tc.front, Message: tc.message}}, preview.Errors)
			out, err := uc.Import(ctx, ImportCardsInput{CardgroupID: testCardgroupID, Payload: payload})
			require.NoError(t, err)
			require.Equal(t, preview.Errors, out.Errors)
			require.Len(t, repo.captured, 2)
			require.Equal(t, domain.CardText("apple"), repo.captured[0].Front)
			require.Equal(t, domain.CardText("cat"), repo.captured[1].Front)
		})
	}
}

func TestCardImportUsecase_ValidSkipValidMixedPayload(t *testing.T) {
	t.Parallel()

	var b strings.Builder
	b.WriteString("apple ")
	b.WriteString(uniqueBack(1))
	b.WriteString("\n")
	b.WriteString("orphan\n")
	b.WriteString("dog ")
	b.WriteString(uniqueBack(2))
	b.WriteString("\n")
	payload := ImportText{Text: b.String()}

	repo := &mockDictCardRepo{inserted: 2}
	tx, _ := dictTxRunner()
	uc := NewCardImportUsecase(ownedCardImportCardgroupRepo("user-1"), repo, tx)

	out, err := uc.Import(authedCtx("user-1"), ImportCardsInput{
		CardgroupID: testCardgroupID,
		Payload:     payload,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out.Inserted != 2 {
		t.Fatalf("Inserted = %d, want 2", out.Inserted)
	}
	if len(out.Errors) != 1 {
		t.Fatalf("expected exactly 1 parse error, got %d: %+v", len(out.Errors), out.Errors)
	}
	if got := out.Errors[0].Kind; got != CardImportErrKindFrontOnly {
		t.Fatalf("Errors[0].Kind = %q, want %q (lone front must be tagged as FRONT_ONLY)", got, CardImportErrKindFrontOnly)
	}
	if got := out.Errors[0].Snippet; got != "orphan" {
		t.Fatalf("Errors[0].Snippet = %q, want %q (parser must capture the WORD token text)", got, "orphan")
	}
	if out.Errors[0].Front != "" {
		t.Fatalf("Errors[0].Front = %q, want empty (skip errors do not carry dedupe token text)", out.Errors[0].Front)
	}
	if repo.upsertCalls != 1 {
		t.Fatalf("expected 1 UpsertManyKeepPositionTx call (valid rows must still persist), got %d", repo.upsertCalls)
	}
	if len(repo.captured) != 2 {
		t.Fatalf("expected 2 captured cards, got %d", len(repo.captured))
	}
}

func TestCardImportUsecase_SkippedLoneFrontDoesNotReachRepository(t *testing.T) {
	t.Parallel()

	payload := ImportText{Text: "existing-front\n"}

	repo := &mockDictCardRepo{}
	tx, calls := dictTxRunner()
	uc := NewCardImportUsecase(ownedCardImportCardgroupRepo("user-1"), repo, tx)

	out, err := uc.Import(authedCtx("user-1"), ImportCardsInput{
		CardgroupID: testCardgroupID,
		Payload:     payload,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out.Inserted != 0 {
		t.Fatalf("Inserted = %d, want 0", out.Inserted)
	}
	if out.Updated != 0 {
		t.Fatalf("Updated = %d, want 0", out.Updated)
	}
	if len(out.Errors) != 1 {
		t.Fatalf("expected exactly 1 parse error, got %d: %+v", len(out.Errors), out.Errors)
	}
	if out.Errors[0].Line != 1 {
		t.Fatalf("Errors[0].Line = %d, want 1", out.Errors[0].Line)
	}
	if out.Errors[0].Message != "skipped: front-only line (no definition)" {
		t.Fatalf("Errors[0].Message = %q, want skipped front-only line", out.Errors[0].Message)
	}
	if got := out.Errors[0].Kind; got != CardImportErrKindFrontOnly {
		t.Fatalf("Errors[0].Kind = %q, want %q (lone front must be tagged as FRONT_ONLY)", got, CardImportErrKindFrontOnly)
	}
	if got := out.Errors[0].Snippet; got != "existing-front" {
		t.Fatalf("Errors[0].Snippet = %q, want %q (parser must capture the WORD token text)", got, "existing-front")
	}
	if out.Errors[0].Front != "" || out.Errors[0].Back != "" {
		t.Fatalf("Errors[0] carried fields: %+v, want empty Front/Back", out.Errors[0])
	}
	if repo.upsertCalls != 0 {
		t.Fatalf("expected 0 repo calls for skipped lone front, got %d", repo.upsertCalls)
	}
	if *calls != 0 {
		t.Fatalf("expected 0 tx invocations for skipped lone front, got %d", *calls)
	}
}

func TestCardImportUsecase_CardgroupLookupErrorBecomesInternal(t *testing.T) {
	t.Parallel()

	pairs := [][2]string{{"apple", jpRunes(3)}}
	payload := buildPayload(t, pairs)

	repo := &mockDictCardRepo{}
	cgRepo := &mockCardImportCardgroupRepo{findErr: errors.New("db died")}
	tx, calls := dictTxRunner()
	uc := NewCardImportUsecase(cgRepo, repo, tx)

	_, err := uc.Import(authedCtx("user-1"), ImportCardsInput{
		CardgroupID: testCardgroupID,
		Payload:     payload,
	})
	assertInternalChain(t, err, "usecase: authorize cardgroup: find by id")
	if cgRepo.findCalls != 1 {
		t.Fatalf("expected 1 cardgroup lookup, got %d", cgRepo.findCalls)
	}
	if repo.upsertCalls != 0 {
		t.Fatalf("expected 0 repo calls when ownership lookup fails, got %d", repo.upsertCalls)
	}
	if *calls != 0 {
		t.Fatalf("expected 0 tx invocations when ownership lookup fails, got %d", *calls)
	}
}

func TestCardImportUsecase_RepoErrorBecomesInternal(t *testing.T) {
	t.Parallel()

	pairs := [][2]string{
		{"apple", jpRunes(3)},
		{"dog", jpRunes(3)},
	}
	payload := buildPayload(t, pairs)

	repo := &mockDictCardRepo{returnErr: errors.New("db: boom")}
	tx, _ := dictTxRunner()
	uc := NewCardImportUsecase(ownedCardImportCardgroupRepo("user-1"), repo, tx)

	_, err := uc.Import(authedCtx("user-1"), ImportCardsInput{
		CardgroupID: testCardgroupID,
		Payload:     payload,
	})
	assertInternalChain(t, err, "usecase: card import: repo")
	if repo.upsertCalls != 1 {
		t.Fatalf("expected 1 UpsertManyKeepPositionTx call (repo was invoked), got %d", repo.upsertCalls)
	}
}

func TestCardImportUsecase_EmptyCardgroupIDBadInput(t *testing.T) {
	t.Parallel()

	pairs := [][2]string{{"apple", jpRunes(3)}}
	payload := buildPayload(t, pairs)

	repo := &mockDictCardRepo{}
	cgRepo := ownedCardImportCardgroupRepo("user-1")
	tx, _ := dictTxRunner()
	uc := NewCardImportUsecase(cgRepo, repo, tx)

	_, err := uc.Import(authedCtx("user-1"), ImportCardsInput{
		CardgroupID: "",
		Payload:     payload,
	})
	assertValidationError(t, err, "cardgroupId", "")
	if cgRepo.findCalls != 0 {
		t.Fatalf("expected 0 cardgroup lookups on empty cardgroupId, got %d", cgRepo.findCalls)
	}
	if repo.upsertCalls != 0 {
		t.Fatalf("expected 0 repo calls on empty cardgroupId, got %d", repo.upsertCalls)
	}
}

func TestCardImportUsecase_EmptyPayloadBadInput(t *testing.T) {
	t.Parallel()

	repo := &mockDictCardRepo{}
	tx, _ := dictTxRunner()
	uc := NewCardImportUsecase(ownedCardImportCardgroupRepo("user-1"), repo, tx)

	_, err := uc.Import(authedCtx("user-1"), ImportCardsInput{
		CardgroupID: testCardgroupID,
		Payload:     ImportText{},
	})
	assertValidationError(t, err, "payload", "")
	if repo.upsertCalls != 0 {
		t.Fatalf("expected 0 repo calls on empty payload, got %d", repo.upsertCalls)
	}
}

func TestCardImportUsecase_BadBase64BadInput(t *testing.T) {
	t.Parallel()

	repo := &mockDictCardRepo{}
	tx, _ := dictTxRunner()
	uc := NewCardImportUsecase(ownedCardImportCardgroupRepo("user-1"), repo, tx)

	_, err := uc.Import(authedCtx("user-1"), ImportCardsInput{
		CardgroupID: testCardgroupID,
		Payload:     ImportText{Malformed: true},
	})
	assertValidationError(t, err, "payload", "")
	if repo.upsertCalls != 0 {
		t.Fatalf("expected 0 repo calls on bad base64, got %d", repo.upsertCalls)
	}
}

func TestCardImportUsecase_DuplicateFrontDeduplicatedAndSurfaced(t *testing.T) {
	t.Parallel()

	fruitBack := string([]rune{0x3042, 0x3043, 0x3044})
	rubbishBack := string([]rune{0x3052, 0x3053, 0x3054})

	raw := "apple " + fruitBack + "\napple " + rubbishBack + "\n"
	payload := ImportText{Text: raw}

	repo := &mockDictCardRepo{inserted: 1, updated: 0}
	tx, _ := dictTxRunner()
	uc := NewCardImportUsecase(ownedCardImportCardgroupRepo("user-1"), repo, tx)

	out, err := uc.Import(authedCtx("user-1"), ImportCardsInput{
		CardgroupID: testCardgroupID,
		Payload:     payload,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out.Inserted != 1 {
		t.Fatalf("Inserted = %d, want 1 (dedup keeps last occurrence)", out.Inserted)
	}
	if len(out.Errors) != 1 {
		t.Fatalf("expected exactly 1 duplicate error, got %d: %+v", len(out.Errors), out.Errors)
	}
	if got := out.Errors[0].Kind; got != CardImportErrKindDuplicate {
		t.Fatalf("Errors[0].Kind = %q, want %q (dropped duplicate must be tagged as DUPLICATE)", got, CardImportErrKindDuplicate)
	}
	if got := out.Errors[0].Front; got != "apple" {
		t.Fatalf("Errors[0].Front = %q, want %q (the duplicate row's front)", got, "apple")
	}
	if got := out.Errors[0].Back; got != fruitBack {
		t.Fatalf("Errors[0].Back = %q, want %q (the dropped row's back)", got, fruitBack)
	}
	if msg := out.Errors[0].Message; !strings.Contains(msg, "apple") || !strings.Contains(msg, rubbishBack) {
		t.Fatalf("Errors[0].Message = %q, want it to name front %q and winning back %q", msg, "apple", rubbishBack)
	}
	if msg := out.Errors[0].Message; strings.Contains(msg, fruitBack) {
		t.Fatalf("Errors[0].Message = %q, must not embed the dropped back %q", msg, fruitBack)
	}
	if got := out.Errors[0].Snippet; got != "" {
		t.Fatalf("Errors[0].Snippet = %q, want empty (dedupe error does not carry a snippet)", got)
	}
	if len(repo.captured) != 1 {
		t.Fatalf("expected 1 card sent to repo, got %d", len(repo.captured))
	}
	if string(repo.captured[0].Back) != rubbishBack {
		t.Fatalf("expected repo card Back=%q (last occurrence wins), got %q", rubbishBack, repo.captured[0].Back)
	}
}

func TestCardImportUsecase_Import_ContextCancelledDuringUpsert(t *testing.T) {
	t.Parallel()

	pairs := [][2]string{{"apple", jpRunes(3)}}
	payload := buildPayload(t, pairs)

	repo := &mockDictCardRepo{returnErr: context.Canceled}
	tx, _ := dictTxRunner()
	uc := NewCardImportUsecase(ownedCardImportCardgroupRepo("user-1"), repo, tx)

	_, err := uc.Import(authedCtx("user-1"), ImportCardsInput{
		CardgroupID: testCardgroupID,
		Payload:     payload,
	})

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected errors.Is(err, context.Canceled)=true, got %T: %v", err, err)
	}
	if repo.upsertCalls != 1 {
		t.Fatalf("expected 1 UpsertManyKeepPositionTx call before cancellation, got %d", repo.upsertCalls)
	}
}

// The cardgroup can be deleted between the ownership check and the upsert (FK violation 23503).
func TestCardImportUsecase_Import_CardgroupDeletedValidation(t *testing.T) {
	t.Parallel()

	pairs := [][2]string{{"apple", jpRunes(3)}}
	payload := buildPayload(t, pairs)

	repo := &mockDictCardRepo{returnErr: repository.ErrCardCardgroupNotFound}
	tx, _ := dictTxRunner()
	uc := NewCardImportUsecase(ownedCardImportCardgroupRepo("user-1"), repo, tx)

	_, err := uc.Import(authedCtx("user-1"), ImportCardsInput{
		CardgroupID: testCardgroupID,
		Payload:     payload,
	})

	assertValidationError(t, err, "cardgroupId", "cardgroup not found")
}

// ASCII keeps the front within a single WORD token.
func stringFront(prefix string, n int) string {
	return prefix + "-" + strconv.Itoa(n)
}

func TestCardImportUsecase_ValidateDetectsRowCap(t *testing.T) {
	t.Parallel()

	const n = cardImportParsedRowCap + 1
	pairs := make([][2]string, n)
	for i := 0; i < n; i++ {
		pairs[i] = [2]string{stringFront("front", i), uniqueBack(i)}
	}
	payload := buildPayload(t, pairs)

	uc := NewCardImportUsecase(ownedCardImportCardgroupRepo("user-1"), nil, nil)
	out, err := uc.Validate(authedCtx("user-1"), learnerPreview(payload))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out.Valid {
		t.Fatal("expected Valid=false for an over-cap payload")
	}
	if len(out.Errors) != 1 {
		t.Fatalf("expected exactly 1 cap error, got %d: %+v", len(out.Errors), out.Errors)
	}
	e := out.Errors[0]
	if e.Kind != CardImportErrKindHard || e.Line != 0 {
		t.Fatalf("expected a HARD Line-0 row-cap error, got %+v", e)
	}
	if len(out.ParsedCards) != 0 {
		t.Fatalf("expected an empty ParsedCards on the over-cap reject, got %d", len(out.ParsedCards))
	}
}

func TestCardImport_BuildLoopReusesValidatedVOs(t *testing.T) {
	t.Parallel()
	process := func(string) ([]textdic.ParsedWord, []textdic.ValidationError) {
		return []textdic.ParsedWord{{Front: " apple ", Back: " fruit ", Line: 1}}, nil
	}
	plan, rejection, err := planCardImport(ImportText{Text: "ignored"}, process, identityKey)
	require.NoError(t, err)
	require.Nil(t, rejection)
	require.Equal(t, []importRow{{line: 1, front: "apple", back: "fruit"}}, plan.rows)
	src, err := os.ReadFile("card_import.go")
	require.NoError(t, err)
	require.Contains(t, string(src), "domain.NewCardFromValidated(")
	require.NotContains(t, string(src), "domain.NewCard(")
}

func TestPlanCardImport_InvalidLaterDuplicateKeepsValidRow(t *testing.T) {
	t.Parallel()
	payload := buildPayload(t, [][2]string{{"apple", uniqueBack(1)}, {"apple", jpRunes(501)}})
	plan, rejection, err := planCardImport(payload, textdic.Process, identityKey)
	require.NoError(t, err)
	require.Nil(t, rejection)
	require.Equal(t, []importRow{{line: 1, front: "apple", back: domain.CardText(uniqueBack(1))}}, plan.rows)
	require.Len(t, plan.warnings, 1)
	require.Equal(t, CardImportErrKindInvalidRow, plan.warnings[0].Kind)
	require.Equal(t, 2, plan.warnings[0].Line)
}

func TestCardImportUsecase_Validate_CountsCardsAfterDedupe(t *testing.T) {
	t.Parallel()
	payload := buildPayload(t, [][2]string{{"apple", uniqueBack(1)}, {"apple", uniqueBack(2)}, {"banana", uniqueBack(3)}})
	uc := NewCardImportUsecase(ownedCardImportCardgroupRepo("user-1"), nil, nil)
	out, err := uc.Validate(authedCtx("user-1"), learnerPreview(payload))
	require.NoError(t, err)
	require.True(t, out.Valid)
	require.Equal(t, []ParsedCard{{Front: "apple", Back: uniqueBack(2), Line: 2}, {Front: "banana", Back: uniqueBack(3), Line: 3}}, out.ParsedCards)
	require.Len(t, out.Errors, 1)
	require.Equal(t, CardImportErrKindDuplicate, out.Errors[0].Kind)
	require.Equal(t, 1, out.Errors[0].Line)
}

func TestCardImportUsecase_Validate_AllRowsSkippedIsInvalid(t *testing.T) {
	t.Parallel()
	uc := NewCardImportUsecase(ownedCardImportCardgroupRepo("user-1"), nil, nil)
	out, err := uc.Validate(authedCtx("user-1"), learnerPreview(ImportText{Text: "orphan"}))
	require.NoError(t, err)
	require.False(t, out.Valid)
	require.Empty(t, out.ParsedCards)
	require.Len(t, out.Errors, 1)
	require.Equal(t, CardImportErrKindFrontOnly, out.Errors[0].Kind)
}

func TestCardImportUsecase_Validate_MasterTargetFoldsCase(t *testing.T) {
	t.Parallel()
	payload := buildPayload(t, [][2]string{{"Apple", uniqueBack(1)}, {"apple", uniqueBack(2)}})
	uc := NewCardImportUsecase(ownedCardImportCardgroupRepo("user-1"), nil, nil)
	ctx := authedCtx("user-1")
	learner, err := uc.Validate(ctx, learnerPreview(payload))
	require.NoError(t, err)
	require.Len(t, learner.ParsedCards, 2)
	require.Empty(t, learner.Errors)
	master, err := uc.Validate(ctx, ValidateCardImportInput{Payload: payload, Target: CardImportTargetMasterCardgroup})
	require.NoError(t, err)
	require.Equal(t, learner.ParsedCards[1:], master.ParsedCards)
	require.Len(t, master.Errors, 1)
	require.Equal(t, CardImportErrKindDuplicate, master.Errors[0].Kind)
}

func TestCardImportUsecase_Validate_RejectsUnknownTarget(t *testing.T) {
	t.Parallel()
	uc := NewCardImportUsecase(ownedCardImportCardgroupRepo("user-1"), nil, nil)
	_, err := uc.Validate(authedCtx("user-1"), ValidateCardImportInput{Payload: ImportText{Text: "orphan"}, Target: "OTHER"})
	assertValidationError(t, err, "target", "target is invalid")
}

func TestCardImportUsecase_Import_SkipsInvalidRowAndImportsTheRest(t *testing.T) {
	t.Parallel()
	pairs := make([][2]string, 300)
	for i := range pairs {
		pairs[i] = [2]string{stringFront("front", i), uniqueBack(i)}
	}
	pairs[149][1] = jpRunes(501)
	repo := &mockDictCardRepo{inserted: 299}
	tx, _ := dictTxRunner()
	uc := NewCardImportUsecase(ownedCardImportCardgroupRepo("user-1"), repo, tx)
	out, err := uc.Import(authedCtx("user-1"), ImportCardsInput{CardgroupID: testCardgroupID, Payload: buildPayload(t, pairs)})
	require.NoError(t, err)
	require.Len(t, repo.captured, 299)
	require.Len(t, out.Errors, 1)
	require.Equal(t, CardImportErrKindInvalidRow, out.Errors[0].Kind)
	require.Equal(t, 150, out.Errors[0].Line)
}

func TestCardImportUsecase_Import_WhitespaceOnlyPayloadIsValidationError(t *testing.T) {
	t.Parallel()
	tx, calls := dictTxRunner()
	uc := NewCardImportUsecase(ownedCardImportCardgroupRepo("user-1"), nil, tx)
	ctx := authedCtx("user-1")
	payload := ImportText{Text: " \t\n "}
	preview, err := uc.Validate(ctx, learnerPreview(payload))
	require.NoError(t, err)
	require.False(t, preview.Valid)
	require.Empty(t, preview.ParsedCards)
	require.Equal(t, []CardImportError{{Line: 1, Kind: CardImportErrKindHard, Message: "empty payload"}}, preview.Errors)
	_, err = uc.Import(ctx, ImportCardsInput{CardgroupID: testCardgroupID, Payload: payload})
	assertValidationError(t, err, "payload", "empty payload")
	require.Zero(t, *calls)
}

func TestCardImport_Import_MalformedCardgroupID_CardgroupNotFound(t *testing.T) {
	t.Parallel()
	forEachMalformedID(t, func(t *testing.T, id string) {
		groups, cards := &mockOwnershipFinder{}, &mockDictCardRepo{}
		tx, calls := dictTxRunner()
		uc := NewCardImportUsecase(groups, cards, tx)
		_, err := uc.Import(authedCtx("caller"), ImportCardsInput{CardgroupID: id, Payload: ImportText{Text: "front back\n"}})
		assertValidationError(t, err, "cardgroupId", "cardgroup not found")
		require.Empty(t, groups.ids)
		require.Zero(t, cards.upsertCalls)
		require.Zero(t, *calls)
	})
}
