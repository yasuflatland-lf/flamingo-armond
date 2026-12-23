package usecase

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/require"

	"backend/internal/domain"
	"backend/internal/repository"
	"backend/internal/textdic"
)

func overCapPayload() string { return strings.Repeat("a", cardImportPayloadByteCap+1) }
func atCapPayload() string   { return strings.Repeat("a", cardImportPayloadByteCap) }

func oversizeMessage() string {
	return fmt.Sprintf("payload exceeds %d bytes", cardImportPayloadByteCap)
}

// The stub avoids parsing a megabyte in byte-cap tests.
func oneWordProcess(t *testing.T, wantCalled bool) func(string) ([]textdic.ParsedWord, []textdic.ValidationError, error) {
	t.Helper()
	return func(string) ([]textdic.ParsedWord, []textdic.ValidationError, error) {
		if !wantCalled {
			t.Fatal("an over-size payload must be rejected before the parser runs")
		}
		return []textdic.ParsedWord{{Front: "apple", Back: "fruit", Line: 1}}, nil, nil
	}
}

type importPayloadCase struct {
	name       string
	payload    string
	validation string
	overCap    bool
	parseErr   error
	process    func(string) ([]textdic.ParsedWord, []textdic.ValidationError, error)
}

func importPayloadCases(t *testing.T) []importPayloadCase {
	t.Helper()
	line := b64("apple " + jpRunes(3))
	parserFailure := errors.New("parser failed")
	return []importPayloadCase{
		{name: "empty", validation: "payload must not be empty"},
		{name: "invalid base64", payload: "!", validation: "payload must be standard base64-encoded text"},
		{name: "at byte cap", payload: b64(atCapPayload()), process: oneWordProcess(t, true)},
		{name: "over byte cap", payload: b64(overCapPayload()), overCap: true},
		{name: "parser failure", payload: line, parseErr: parserFailure, process: func(string) ([]textdic.ParsedWord, []textdic.ValidationError, error) {
			return nil, nil, parserFailure
		}},
		{name: "default parser", payload: line},
	}
}

func TestDecodeAndParseImportPayload(t *testing.T) {
	t.Parallel()
	const wrap = "usecase: test import"
	for _, tc := range importPayloadCases(t) {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			process := tc.process
			if tc.validation != "" || tc.overCap {
				process = func(string) ([]textdic.ParsedWord, []textdic.ValidationError, error) {
					t.Fatalf("unexpected parser call for %s", tc.name)
					return nil, nil, nil
				}
			}
			words, parseErrs, v, err := decodeAndParseImportPayload(tc.payload, process, wrap)
			if tc.overCap {
				require.NoError(t, err)
				require.Equal(t, &capViolation{Line: 0, Field: "payload", Message: oversizeMessage()}, v)
				require.Nil(t, words)
				require.Nil(t, parseErrs)
				return
			}
			require.Nil(t, v)
			switch {
			case tc.validation != "":
				assertValidationError(t, err, "payload", tc.validation)
			case tc.parseErr != nil:
				assertInternalChain(t, err, wrap+": parse")
				require.ErrorIs(t, err, tc.parseErr)
			default:
				require.NoError(t, err)
				require.Empty(t, parseErrs)
				require.Len(t, words, 1)
				require.Equal(t, "apple", words[0].Front)
			}
		})
	}
}

func TestCardImport_PreviewAndCommitAgreeOnPayloadRejects(t *testing.T) {
	t.Parallel()
	for _, tc := range importPayloadCases(t) {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			tx, _ := dictTxRunner()
			uc := NewCardImportUsecase(ownedCardImportCardgroupRepo("user-1"), &mockDictCardRepo{inserted: 1}, tx)
			uc.processCardImport = tc.process
			ctx := authedCtx("user-1")
			preview, previewErr := uc.Validate(ctx, learnerPreview(tc.payload))
			_, commitErr := uc.Import(ctx, ImportCardsInput{CardgroupID: "cg-target", Payload: tc.payload})
			previewReject := previewErr != nil || (!preview.Valid && slices.ContainsFunc(preview.Errors, func(e CardImportError) bool {
				return e.Line == 0 && e.Kind == CardImportErrKindHard
			}))
			require.Equal(t, tc.validation != "" || tc.overCap || tc.parseErr != nil, previewReject)
			require.Equal(t, previewReject, commitErr != nil, "commit error: %v", commitErr)
		})
	}
}

func TestPlanCardImport_DuplicateWarningMessageBound(t *testing.T) {
	t.Parallel()

	const droppedBack = "old"
	longText := "a" + strings.Repeat("\u0301", 200_000)
	longFront := "b" + strings.Repeat("\u0301", 1_000)
	frontAtLimit := "c" + strings.Repeat("\u0301", 99)
	for _, tc := range []struct {
		name, front, back, wantFront, wantBack string
	}{
		{"long back", "apple", longText, "apple", "a" + strings.Repeat("\u0301", 99) + "..."},
		{"long front", longFront, "fruit", "b" + strings.Repeat("\u0301", 99) + "...", "fruit"},
		{"short text", "cafe\u0301", "beverage", "cafe\u0301", "beverage"},
		{"exactly 100 runes", frontAtLimit, frontAtLimit, frontAtLimit, frontAtLimit},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			const droppedCount = 4
			payload := b64(strings.Repeat(tc.front+"\t"+droppedBack+"\n", droppedCount) + tc.front + "\t" + tc.back)
			plan, rejection, err := planCardImport(payload, nil, identityKey, "usecase: test")
			require.NoError(t, err)
			require.Nil(t, rejection)
			require.Equal(t, []importRow{{line: droppedCount + 1, front: domain.CardText(tc.front), back: domain.CardText(tc.back)}}, plan.rows)
			require.Len(t, plan.warnings, droppedCount)
			for i, warning := range plan.warnings {
				require.Equal(t, i+1, warning.Line)
				require.Equal(t, CardImportErrKindDuplicate, warning.Kind)
				require.Equal(t, tc.front, warning.Front)
				require.Equal(t, droppedBack, warning.Back)
				require.LessOrEqual(t, len(warning.Message), 900)
				require.True(t, utf8.ValidString(warning.Message))
				require.Equal(t, fmt.Sprintf("duplicated front (%s) was overridden with the new back (%s)", tc.wantFront, tc.wantBack), warning.Message)
			}
		})
	}
}

func TestCardImportUsecase_Import_OverSizePayloadIsTopLevelValidationError(t *testing.T) {
	t.Parallel()

	repo := &mockDictCardRepo{}
	tx, txCalls := dictTxRunner()
	uc := NewCardImportUsecase(ownedCardImportCardgroupRepo("user-1"), repo, tx)
	uc.processCardImport = oneWordProcess(t, false)

	_, err := uc.Import(authedCtx("user-1"), ImportCardsInput{CardgroupID: "cg-target", Payload: b64(overCapPayload())})

	assertValidationError(t, err, "payload", oversizeMessage())
	require.Zero(t, *txCalls, "over-size payload must not open a transaction")
	require.Zero(t, repo.upsertCalls, "over-size payload must not reach the repository")
}

func TestMasterCard_ImportMasterCards_OverSizePayloadIsTopLevelValidationError(t *testing.T) {
	t.Parallel()

	mc := &mockMasterCardWriteRepo{}
	tx, txCalls := dictTxRunner()
	uc := newMasterCardImportUC(t, mc, tx, true, oneWordProcess(t, false))

	_, err := uc.ImportMasterCards(authedCtx("admin1"), ImportMasterCardsInput{MasterCardgroupID: "m1", Payload: b64(overCapPayload())})

	assertValidationError(t, err, "payload", oversizeMessage())
	require.Zero(t, *txCalls, "over-size payload must not open a transaction")
	require.Zero(t, mc.upsertCalls, "over-size payload must not reach the repository")
}

func TestCardImportUsecase_Import_PayloadExactlyAtByteCapIsAccepted(t *testing.T) {
	t.Parallel()

	repo := &mockDictCardRepo{inserted: 1}
	tx, txCalls := dictTxRunner()
	uc := NewCardImportUsecase(ownedCardImportCardgroupRepo("user-1"), repo, tx)
	uc.processCardImport = oneWordProcess(t, true)

	out, err := uc.Import(authedCtx("user-1"), ImportCardsInput{CardgroupID: "cg-target", Payload: b64(atCapPayload())})

	require.NoError(t, err)
	require.Equal(t, int64(1), out.Inserted)
	require.Equal(t, 1, *txCalls)
}

func TestMasterCard_ImportMasterCards_PayloadExactlyAtByteCapIsAccepted(t *testing.T) {
	t.Parallel()

	mc := &mockMasterCardWriteRepo{upsertResult: repository.UpsertManyTxResult{Inserted: 1}}
	tx, txCalls := dictTxRunner()
	uc := newMasterCardImportUC(t, mc, tx, true, oneWordProcess(t, true))

	out, err := uc.ImportMasterCards(authedCtx("admin1"), ImportMasterCardsInput{MasterCardgroupID: "m1", Payload: b64(atCapPayload())})

	require.NoError(t, err)
	require.Equal(t, int64(1), out.Inserted)
	require.Equal(t, 1, *txCalls)
}

func TestCardImportUsecase_Validate_OverSizePayloadIsHardLineZero(t *testing.T) {
	t.Parallel()

	uc := NewCardImportUsecase(ownedCardImportCardgroupRepo("user-1"), nil, nil)
	uc.processCardImport = oneWordProcess(t, false)

	out, err := uc.Validate(authedCtx("user-1"), learnerPreview(b64(overCapPayload())))

	require.NoError(t, err)
	require.False(t, out.Valid)
	require.Empty(t, out.ParsedCards, "an over-size payload is never previewed row by row")
	require.Len(t, out.Errors, 1)
	require.Equal(t, 0, out.Errors[0].Line)
	require.Equal(t, CardImportErrKindHard, out.Errors[0].Kind)
	require.Equal(t, oversizeMessage(), out.Errors[0].Message)
}

func TestMasterCard_ImportMasterCards_BuildsRowsFromValidatedVOs(t *testing.T) {
	t.Parallel()

	process := func(string) ([]textdic.ParsedWord, []textdic.ValidationError, error) {
		return []textdic.ParsedWord{{Front: "  Apple  ", Back: "  fruit  ", Line: 1}}, nil, nil
	}
	mc := &mockMasterCardWriteRepo{upsertResult: repository.UpsertManyTxResult{Inserted: 1}}
	tx, _ := dictTxRunner()
	uc := newMasterCardImportUC(t, mc, tx, true, process)

	_, err := uc.ImportMasterCards(authedCtx("admin1"), ImportMasterCardsInput{MasterCardgroupID: "m1", Payload: b64("ignored")})

	require.NoError(t, err)
	require.Len(t, mc.upsertCaptured, 1)
	require.Equal(t, domain.CardText("Apple"), mc.upsertCaptured[0].Front)
	require.Equal(t, domain.CardText("fruit"), mc.upsertCaptured[0].Back)
}

// Both constructors trim identically, so the stored text cannot reveal a second grapheme scan.
func TestMasterCard_ImportMasterCards_UsesTheValidatedConstructor(t *testing.T) {
	t.Parallel()

	src, err := os.ReadFile("master_card.go")
	require.NoError(t, err)
	const marker = "func (u *masterCardUsecase) ImportMasterCards("
	start := strings.Index(string(src), marker)
	require.GreaterOrEqual(t, start, 0, "ImportMasterCards must exist in master_card.go")
	body := string(src)[start:]
	if end := strings.Index(body[len(marker):], "\nfunc "); end >= 0 {
		body = body[:len(marker)+end]
	}

	require.Contains(t, body, "domain.NewMasterCardFromValidated(",
		"the import build loop must reuse the planned CardText values")
	require.NotContains(t, body, "domain.NewMasterCard(",
		"domain.NewMasterCard re-parses both sides — a second grapheme scan per row")
}
