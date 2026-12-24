package usecase

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/rotisserie/eris"
	"github.com/stretchr/testify/require"

	"backend/internal/domain"
	"backend/internal/repository"
	"backend/internal/usecase/ucerr"
)

type mockCardRepository struct {
	findResult         *domain.Card
	findErr            error
	createErr          error
	capturedCreate     *domain.Card
	updateResult       *domain.Card
	updateErr          error
	updateCalls        int
	capturedPatch      repository.CardUpdate
	deleteErr          error
	deleteCalls        []string
	findByIDCalls      int
	findForUpdateCalls int

	deleteByIDsResult int64
	deleteByIDsErr    error
	deleteByIDsCalls  int
	capturedDeleteIDs []string
	capturedDeleteOwn string

	findPageRows     []*domain.Card
	findPageTotal    int64
	countFn          func(context.Context, string, *string) (int64, error)
	findPageErr      error
	capturedFindPage struct {
		cardgroupID string
		after       *repository.CardCursor
		first       int
		search      *string
	}

	findByCardgroupAndFrontResult                *domain.Card
	findByCardgroupAndFrontErr                   error
	findByCardgroupAndFrontCalledWithCardgroupID string
	findByCardgroupAndFrontCalledWithFront       string
}

func (m *mockCardRepository) FindByID(_ context.Context, _ string) (*domain.Card, error) {
	m.findByIDCalls++
	return m.findResult, m.findErr
}
func (m *mockCardRepository) LockSwipeTargetTx(_ context.Context, _ repository.Tx, _ string, _ domain.CardgroupID, _ domain.UserID) (repository.SwipeTarget, error) {
	m.findForUpdateCalls++
	if m.findErr != nil {
		return repository.SwipeTarget{}, m.findErr
	}
	return repository.SwipeTarget{CardID: m.findResult.ID, CardgroupID: m.findResult.CardgroupID}, nil
}
func (m *mockCardRepository) DeleteByIDs(_ context.Context, ownerID string, ids []string) (int64, error) {
	m.deleteByIDsCalls++
	m.capturedDeleteOwn = ownerID
	m.capturedDeleteIDs = append([]string(nil), ids...)
	return m.deleteByIDsResult, m.deleteByIDsErr
}
func (m *mockCardRepository) Create(_ context.Context, card *domain.Card) error {
	m.capturedCreate = card
	return m.createErr
}
func (m *mockCardRepository) FindByCardgroupAndFront(_ context.Context, cardgroupID string, front string) (*domain.Card, error) {
	m.findByCardgroupAndFrontCalledWithCardgroupID = cardgroupID
	m.findByCardgroupAndFrontCalledWithFront = front
	return m.findByCardgroupAndFrontResult, m.findByCardgroupAndFrontErr
}
func (m *mockCardRepository) Update(_ context.Context, _ string, patch repository.CardUpdate) (*domain.Card, error) {
	m.updateCalls++
	m.capturedPatch = patch
	return m.updateResult, m.updateErr
}
func (m *mockCardRepository) Delete(_ context.Context, id string) error {
	m.deleteCalls = append(m.deleteCalls, id)
	return m.deleteErr
}
func (m *mockCardRepository) FindPageByCardgroup(
	_ context.Context,
	cardgroupID string,
	after *repository.CardCursor,
	first int,
	search *string,
) ([]*domain.Card, error) {
	m.capturedFindPage.cardgroupID = cardgroupID
	m.capturedFindPage.after = after
	m.capturedFindPage.first = first
	m.capturedFindPage.search = search
	return m.findPageRows, m.findPageErr
}

func (m *mockCardRepository) CountByCardgroup(ctx context.Context, cardgroupID string, search *string) (int64, error) {
	if m.countFn != nil {
		return m.countFn(ctx, cardgroupID, search)
	}
	return m.findPageTotal, nil
}

type mockUserCardFSRSRepository struct {
	byCardID map[string]*domain.UserCardFSRS
	findErr  error
}

func (m *mockUserCardFSRSRepository) FindByUserAndCardIDs(_ context.Context, _ string, ids []string) (map[string]*domain.UserCardFSRS, error) {
	if m.findErr != nil {
		return nil, m.findErr
	}
	out := make(map[string]*domain.UserCardFSRS, len(ids))
	for _, id := range ids {
		if ucs := m.byCardID[id]; ucs != nil {
			out[id] = ucs
		}
	}
	return out, nil
}

func (m *mockUserCardFSRSRepository) FindByUserAndCardIDsTx(_ context.Context, _ repository.Tx, _ string, ids []string) (map[string]*domain.UserCardFSRS, error) {
	return m.FindByUserAndCardIDs(context.Background(), "", ids)
}

type mockCardgroupRepoForCard struct {
	findByIDCalls int
	findResult    *domain.Cardgroup
	findErr       error
}

func (m *mockCardgroupRepoForCard) FindByID(_ context.Context, _ string) (*domain.Cardgroup, error) {
	m.findByIDCalls++
	return m.findResult, m.findErr
}

func TestCardUsecase_Create(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name          string
		ctx           context.Context
		cardgroup     *domain.Cardgroup
		cardgroupErr  error
		input         CreateCardInput
		wantErrCode   string
		wantErrField  string
		wantCreatedID string
	}{
		{
			name:        "anonymous",
			ctx:         anonCtx(),
			input:       CreateCardInput{CardgroupID: "cg1", Front: "front", Back: "back"},
			wantErrCode: "UNAUTHENTICATED",
		},
		{
			name:         "missing cardgroup",
			ctx:          authedCtx("u1"),
			cardgroupErr: repository.ErrNotFound,
			input:        CreateCardInput{CardgroupID: "missing", Front: "front", Back: "back"},
			wantErrCode:  "BAD_USER_INPUT",
			wantErrField: "cardgroupId",
		},
		{
			name:         "empty cardgroup id",
			ctx:          authedCtx("u1"),
			cardgroupErr: repository.ErrNotFound,
			input:        CreateCardInput{CardgroupID: "", Front: "front", Back: "back"},
			wantErrCode:  "BAD_USER_INPUT",
			wantErrField: "cardgroupId",
		},
		{
			name:         "non owner",
			ctx:          authedCtx("u2"),
			cardgroup:    &domain.Cardgroup{ID: domain.CardgroupID("cg1"), OwnerID: "u1"},
			input:        CreateCardInput{CardgroupID: "cg1", Front: "front", Back: "back"},
			wantErrCode:  "BAD_USER_INPUT",
			wantErrField: "cardgroupId",
		},
		{
			name:         "empty front",
			ctx:          authedCtx("u1"),
			cardgroup:    &domain.Cardgroup{ID: domain.CardgroupID("cg1"), OwnerID: "u1"},
			input:        CreateCardInput{CardgroupID: "cg1", Front: "", Back: "back"},
			wantErrCode:  "BAD_USER_INPUT",
			wantErrField: "front",
		},
		{
			name:         "NUL in Front returns BAD_USER_INPUT",
			ctx:          authedCtx("u1"),
			cardgroup:    &domain.Cardgroup{ID: domain.CardgroupID("cg1"), OwnerID: "u1"},
			input:        CreateCardInput{CardgroupID: "cg1", Front: "a\x00b", Back: "back"},
			wantErrCode:  "BAD_USER_INPUT",
			wantErrField: "front",
		},
		{
			name:          "success trims and initializes fsrs",
			ctx:           authedCtx("u1"),
			cardgroup:     &domain.Cardgroup{ID: domain.CardgroupID("cg1"), OwnerID: "u1"},
			input:         CreateCardInput{CardgroupID: "cg1", Front: " front ", Back: " back "},
			wantCreatedID: "cg1",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			cardRepo := &mockCardRepository{}
			cgRepo := &mockCardgroupRepoForCard{findResult: tc.cardgroup, findErr: tc.cardgroupErr}
			uc := NewCardUsecase(cardRepo, cgRepo, newTestLogger())

			got, err := uc.Create(tc.ctx, tc.input)

			if tc.wantErrCode != "" {
				if err == nil {
					t.Fatal("expected error, got nil")
				}
				switch tc.wantErrCode {
				case "UNAUTHENTICATED":
					assertUnauthenticated(t, err)
				case "BAD_USER_INPUT":
					assertValidationError(t, err, tc.wantErrField, "")
				default:
					t.Fatalf("unhandled wantErrCode %q in table test", tc.wantErrCode)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got.Card == nil || string(got.Card.CardgroupID) != tc.wantCreatedID {
				t.Fatalf("unexpected outcome: %+v", got)
			}
			if cardRepo.capturedCreate == nil {
				t.Fatal("expected repo.Create call")
			}
			if got.Card.Front != domain.CardText("front") || got.Card.Back != domain.CardText("back") {
				t.Fatalf("expected trimmed text, got front=%q back=%q", got.Card.Front, got.Card.Back)
			}
		})
	}
}

func TestCardUsecase_Create_StampsClockInstant(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 5, 13, 8, 30, 0, 0, time.FixedZone("UTC+9", 9*60*60))
	cardRepo := &mockCardRepository{}
	uc := &cardUsecase{
		clock:         fixedClock{now: now},
		cardRepo:      cardRepo,
		cardgroupRepo: &mockCardgroupRepoForCard{findResult: &domain.Cardgroup{ID: "cg1", OwnerID: "u1"}},
		logger:        newTestLogger(),
	}

	_, err := uc.Create(authedCtx("u1"), CreateCardInput{CardgroupID: "cg1", Front: "front", Back: "back"})
	require.NoError(t, err)
	require.NotNil(t, cardRepo.capturedCreate)
	require.Equal(t, now.UTC(), cardRepo.capturedCreate.CreatedAt)
}

func TestCardUsecase_Create_FrontTooLong(t *testing.T) {
	t.Parallel()

	cardRepo := &mockCardRepository{}
	cgRepo := &mockCardgroupRepoForCard{findResult: &domain.Cardgroup{ID: domain.CardgroupID("cg1"), OwnerID: "u1"}}
	uc := NewCardUsecase(cardRepo, cgRepo, newTestLogger())

	_, err := uc.Create(authedCtx("u1"), CreateCardInput{
		CardgroupID: "cg1",
		Front:       strings.Repeat("a", 501),
		Back:        "back",
	})
	assertValidationError(t, err, "front", "")
}

func TestCardUsecase_Create_BackTooLong(t *testing.T) {
	t.Parallel()

	cardRepo := &mockCardRepository{}
	cgRepo := &mockCardgroupRepoForCard{findResult: &domain.Cardgroup{ID: domain.CardgroupID("cg1"), OwnerID: "u1"}}
	uc := NewCardUsecase(cardRepo, cgRepo, newTestLogger())

	_, err := uc.Create(authedCtx("u1"), CreateCardInput{
		CardgroupID: "cg1",
		Front:       "front",
		Back:        strings.Repeat("a", 501),
	})
	assertValidationError(t, err, "back", "")
}

// Deleting the cardgroup between authorization and insertion can trigger a foreign key violation (23503).
func TestCardUsecase_Create_CardgroupDeletedValidation(t *testing.T) {
	t.Parallel()

	cardRepo := &mockCardRepository{createErr: repository.ErrCardCardgroupNotFound}
	cgRepo := &mockCardgroupRepoForCard{findResult: &domain.Cardgroup{ID: domain.CardgroupID("cg1"), OwnerID: "u1"}}
	uc := NewCardUsecase(cardRepo, cgRepo, newTestLogger())

	_, err := uc.Create(authedCtx("u1"), CreateCardInput{
		CardgroupID: "cg1",
		Front:       "front",
		Back:        "back",
	})
	assertValidationError(t, err, "cardgroupId", "cardgroup not found")
}

func TestCardUsecase_Update_NonOwnerAndPatch(t *testing.T) {
	t.Parallel()

	existing := &domain.Card{
		ID:          "card1",
		CardgroupID: domain.CardgroupID("cg1"),
		CardFace: domain.CardFace{
			Front: domain.CardText("old front"),
			Back:  domain.CardText("old back"),
		},
	}

	t.Run("non owner", func(t *testing.T) {
		t.Parallel()
		uc := NewCardUsecase(&mockCardRepository{findResult: existing},
			&mockCardgroupRepoForCard{findResult: &domain.Cardgroup{ID: domain.CardgroupID("cg1"), OwnerID: "u1"}},
			newTestLogger(),
		)
		out, err := uc.Update(authedCtx("u2"), "card1", UpdateCardInput{Front: ptr("new")})
		require.NoError(t, err)
		require.Equal(t, NewInputValidationInfo("id", "card not found"), out.Validation)
	})

	t.Run("valid partial update", func(t *testing.T) {
		t.Parallel()
		newFront := "new front"
		// Mutating the shared fixture would race with the parallel "non owner" subtest.
		existingFront := &domain.Card{
			ID:          "card1",
			CardgroupID: domain.CardgroupID("cg1"),
			CardFace: domain.CardFace{
				Front: domain.CardText("old front"),
				Back:  domain.CardText("old back"),
			},
		}
		cardRepo := &mockCardRepository{
			findResult:   existingFront,
			updateResult: &domain.Card{ID: "card1", CardgroupID: domain.CardgroupID("cg1"), CardFace: domain.CardFace{Front: domain.CardText(newFront), Back: "old back"}},
		}
		uc := NewCardUsecase(cardRepo,
			&mockCardgroupRepoForCard{findResult: &domain.Cardgroup{ID: domain.CardgroupID("cg1"), OwnerID: "u1"}},
			newTestLogger(),
		)
		outcome, err := uc.Update(authedCtx("u1"), "card1", UpdateCardInput{Front: ptr(" new front ")})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if outcome.Card == nil {
			t.Fatal("expected non-nil Card on success")
		}
		if outcome.Card.Front != domain.CardText(newFront) {
			t.Fatalf("front = %q, want %q", outcome.Card.Front, newFront)
		}
		if outcome.Validation != nil {
			t.Fatalf("expected nil Validation on success, got %+v", outcome.Validation)
		}
		if cardRepo.capturedPatch.Front == nil || *cardRepo.capturedPatch.Front != newFront {
			t.Fatalf("unexpected patch: %+v", cardRepo.capturedPatch)
		}
		if existingFront.Front != domain.CardText(newFront) {
			t.Fatalf("aggregate not mutated: existingFront.Front = %q, want %q", existingFront.Front, newFront)
		}
		if cardRepo.capturedPatch.Back != nil {
			t.Fatalf("back should be unchanged: %+v", cardRepo.capturedPatch)
		}
	})

	t.Run("valid partial update back", func(t *testing.T) {
		t.Parallel()
		newBack := "new back"
		existingBack := &domain.Card{
			ID:          "card1",
			CardgroupID: domain.CardgroupID("cg1"),
			CardFace: domain.CardFace{
				Front: domain.CardText("old front"),
				Back:  domain.CardText("old back"),
			},
		}
		cardRepo := &mockCardRepository{
			findResult:   existingBack,
			updateResult: &domain.Card{ID: "card1", CardgroupID: domain.CardgroupID("cg1"), CardFace: domain.CardFace{Front: "old front", Back: domain.CardText(newBack)}},
		}
		uc := NewCardUsecase(cardRepo,
			&mockCardgroupRepoForCard{findResult: &domain.Cardgroup{ID: domain.CardgroupID("cg1"), OwnerID: "u1"}},
			newTestLogger(),
		)
		outcome, err := uc.Update(authedCtx("u1"), "card1", UpdateCardInput{Back: ptr(" new back ")})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if outcome.Card == nil {
			t.Fatal("expected non-nil Card on success")
		}
		if outcome.Card.Back != domain.CardText(newBack) {
			t.Fatalf("back = %q, want %q", outcome.Card.Back, newBack)
		}
		if outcome.Validation != nil {
			t.Fatalf("expected nil Validation on success, got %+v", outcome.Validation)
		}
		if cardRepo.capturedPatch.Back == nil || *cardRepo.capturedPatch.Back != newBack {
			t.Fatalf("unexpected patch: %+v", cardRepo.capturedPatch)
		}
		if existingBack.Back != domain.CardText(newBack) {
			t.Fatalf("aggregate not mutated: existing.Back = %q, want %q", existingBack.Back, newBack)
		}
		if cardRepo.capturedPatch.Front != nil {
			t.Fatalf("front should be unchanged: %+v", cardRepo.capturedPatch)
		}
	})
}

func TestCardUsecase_Update_EmptyFront_ValidationVariant(t *testing.T) {
	t.Parallel()

	existing := &domain.Card{
		ID:          "card1",
		CardgroupID: domain.CardgroupID("cg1"),
		CardFace: domain.CardFace{
			Front: domain.CardText("old front"),
			Back:  domain.CardText("old back"),
		},
	}
	cardRepo := &mockCardRepository{findResult: existing}
	uc := NewCardUsecase(cardRepo,
		&mockCardgroupRepoForCard{findResult: &domain.Cardgroup{ID: domain.CardgroupID("cg1"), OwnerID: "u1"}},
		newTestLogger(),
	)

	outcome, err := uc.Update(authedCtx("u1"), "card1", UpdateCardInput{Front: ptr("")})

	if err != nil {
		t.Fatalf("expected nil error (validation goes to outcome), got: %v", err)
	}
	if outcome.Card != nil {
		t.Fatal("expected nil Card on validation failure")
	}
	if outcome.Validation == nil {
		t.Fatal("expected non-nil Validation on empty front")
	}
	if outcome.Validation.Field != "front" {
		t.Fatalf("expected Validation.Field=%q, got %q", "front", outcome.Validation.Field)
	}
	if cardRepo.capturedPatch.Front != nil {
		t.Fatal("repository.Update must not be called on validation failure")
	}
}

func TestCardUsecase_Update_FrontTooLong(t *testing.T) {
	t.Parallel()

	existing := &domain.Card{
		ID:          "card1",
		CardgroupID: domain.CardgroupID("cg1"),
		CardFace: domain.CardFace{
			Front: domain.CardText("old front"),
			Back:  domain.CardText("old back"),
		},
	}
	cardRepo := &mockCardRepository{findResult: existing}
	uc := NewCardUsecase(cardRepo,
		&mockCardgroupRepoForCard{findResult: &domain.Cardgroup{ID: domain.CardgroupID("cg1"), OwnerID: "u1"}},
		newTestLogger(),
	)

	overMax := strings.Repeat("a", 501)
	outcome, err := uc.Update(authedCtx("u1"), "card1", UpdateCardInput{Front: &overMax})

	if err != nil {
		t.Fatalf("expected nil error (validation goes to outcome), got: %v", err)
	}
	if outcome.Card != nil {
		t.Fatal("expected nil Card on validation failure")
	}
	if outcome.Validation == nil || outcome.Validation.Field != "front" {
		t.Fatalf("outcome.Validation = %+v, want field=front", outcome.Validation)
	}
}

func TestCardUsecase_Update_BackTooLong(t *testing.T) {
	t.Parallel()

	existing := &domain.Card{
		ID:          "card1",
		CardgroupID: domain.CardgroupID("cg1"),
		CardFace: domain.CardFace{
			Front: domain.CardText("old front"),
			Back:  domain.CardText("old back"),
		},
	}
	cardRepo := &mockCardRepository{findResult: existing}
	uc := NewCardUsecase(cardRepo,
		&mockCardgroupRepoForCard{findResult: &domain.Cardgroup{ID: domain.CardgroupID("cg1"), OwnerID: "u1"}},
		newTestLogger(),
	)

	overMax := strings.Repeat("a", 501)
	outcome, err := uc.Update(authedCtx("u1"), "card1", UpdateCardInput{Back: &overMax})

	if err != nil {
		t.Fatalf("expected nil error (validation goes to outcome), got: %v", err)
	}
	if outcome.Card != nil {
		t.Fatal("expected nil Card on validation failure")
	}
	if outcome.Validation == nil || outcome.Validation.Field != "back" {
		t.Fatalf("outcome.Validation = %+v, want field=back", outcome.Validation)
	}
}

func TestCardUsecase_Update_RepoError_InfraChannel(t *testing.T) {
	t.Parallel()

	existing := &domain.Card{
		ID:          "card1",
		CardgroupID: domain.CardgroupID("cg1"),
		CardFace: domain.CardFace{
			Front: domain.CardText("old front"),
			Back:  domain.CardText("old back"),
		},
	}
	cardRepo := &mockCardRepository{
		findResult: existing,
		updateErr:  errors.New("db: storage failure"),
	}
	uc := NewCardUsecase(cardRepo,
		&mockCardgroupRepoForCard{findResult: &domain.Cardgroup{ID: domain.CardgroupID("cg1"), OwnerID: "u1"}},
		newTestLogger(),
	)

	_, err := uc.Update(authedCtx("u1"), "card1", UpdateCardInput{Front: ptr("new front")})

	if err == nil {
		t.Fatal("expected error from repo, got nil")
	}
	assertInternalChain(t, err, "usecase: card: update: repo update")
}

func TestCardUsecase_Update_DuplicateFront_ValidationError(t *testing.T) {
	t.Parallel()

	existing := &domain.Card{
		ID:          "card1",
		CardgroupID: domain.CardgroupID("cg1"),
		CardFace: domain.CardFace{
			Front: domain.CardText("colour"),
			Back:  domain.CardText("old back"),
		},
	}
	cardRepo := &mockCardRepository{
		findResult: existing,
		updateErr:  repository.ErrCardDuplicateFront,
	}
	uc := NewCardUsecase(cardRepo,
		&mockCardgroupRepoForCard{findResult: &domain.Cardgroup{ID: domain.CardgroupID("cg1"), OwnerID: "u1"}},
		newTestLogger(),
	)

	outcome, err := uc.Update(authedCtx("u1"), "card1", UpdateCardInput{Front: ptr("color")})

	assertValidationError(t, err, "front", "A card with this front already exists in this cardgroup")
	if outcome.Card != nil {
		t.Fatal("expected nil Card on duplicate front")
	}
	if outcome.Validation != nil {
		t.Fatal("duplicate front travels the error channel, not outcome.Validation")
	}
}

func TestCardUsecase_Update_FindRepoError_Wrapped(t *testing.T) {
	t.Parallel()

	cardRepo := &mockCardRepository{findErr: errors.New("db down")}
	uc := NewCardUsecase(cardRepo, &mockCardgroupRepoForCard{}, newTestLogger())

	_, err := uc.Update(authedCtx("u1"), "c1", UpdateCardInput{})
	require.NotErrorIs(t, err, ucerr.ErrUnauthenticated)
	assertInternalChain(t, err, "usecase: card: update: find by id")
	require.ErrorIs(t, err, cardRepo.findErr)
}

func TestCardUsecase_Update_NotFoundMasksExistence(t *testing.T) {
	t.Parallel()

	uc := NewCardUsecase(&mockCardRepository{findErr: repository.ErrNotFound},
		&mockCardgroupRepoForCard{},
		newTestLogger(),
	)

	out, err := uc.Update(authedCtx("u1"), "missing", UpdateCardInput{})
	require.NoError(t, err)
	require.Equal(t, NewInputValidationInfo("id", "card not found"), out.Validation)
}

func TestCardUsecase_AnonymousRejectedBeforeRead(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name string
		ctx  context.Context
	}{
		{"missing_user", anonCtx()},
		{"empty_sub", authedCtx("")},
	} {
		t.Run("Update/"+tc.name, func(t *testing.T) {
			cards := &mockCardRepository{findErr: repository.ErrNotFound}
			uc := NewCardUsecase(cards, &mockCardgroupRepoForCard{}, newTestLogger())

			_, err := uc.Update(tc.ctx, "card-1", UpdateCardInput{})
			assertUnauthenticated(t, err)
			require.Zero(t, cards.findByIDCalls)
		})
		t.Run("Delete/"+tc.name, func(t *testing.T) {
			cards := &mockCardRepository{findErr: repository.ErrNotFound}
			uc := NewCardUsecase(cards, &mockCardgroupRepoForCard{}, newTestLogger())

			err := uc.Delete(tc.ctx, "card-1")
			assertUnauthenticated(t, err)
			require.Zero(t, cards.findByIDCalls)
			require.Empty(t, cards.deleteCalls)
		})
	}
}

func TestCardUsecase_Delete_Success(t *testing.T) {
	t.Parallel()

	cards := &mockCardRepository{findResult: &domain.Card{ID: "card-1", CardgroupID: "cg1"}}
	groups := &mockCardgroupRepoForCard{findResult: &domain.Cardgroup{ID: "cg1", OwnerID: "u1"}}
	uc := NewCardUsecase(cards, groups, newTestLogger())

	require.NoError(t, uc.Delete(authedCtx("u1"), "card-1"))
	require.Equal(t, []string{"card-1"}, cards.deleteCalls)
}

func TestCardUsecase_Delete_Errors(t *testing.T) {
	t.Parallel()

	t.Run("non_owner", func(t *testing.T) {
		cards := &mockCardRepository{findResult: &domain.Card{ID: "card-1", CardgroupID: "cg1"}}
		groups := &mockCardgroupRepoForCard{findResult: &domain.Cardgroup{ID: "cg1", OwnerID: "other"}}
		uc := NewCardUsecase(cards, groups, newTestLogger())

		err := uc.Delete(authedCtx("u1"), "card-1")
		assertValidationError(t, err, "id", "card not found")
		require.Empty(t, cards.deleteCalls)
	})

	t.Run("find", func(t *testing.T) {
		findErr := errors.New("read failed")
		cards := &mockCardRepository{findErr: findErr}
		uc := NewCardUsecase(cards, &mockCardgroupRepoForCard{}, newTestLogger())

		err := uc.Delete(authedCtx("u1"), "card-1")
		assertInternalChain(t, err, "usecase: card: delete: find by id")
		require.ErrorIs(t, err, findErr)
		require.Empty(t, cards.deleteCalls)
	})

	t.Run("delete", func(t *testing.T) {
		deleteErr := errors.New("write failed")
		cards := &mockCardRepository{findResult: &domain.Card{ID: "card-1", CardgroupID: "cg1"}, deleteErr: deleteErr}
		groups := &mockCardgroupRepoForCard{findResult: &domain.Cardgroup{ID: "cg1", OwnerID: "u1"}}
		uc := NewCardUsecase(cards, groups, newTestLogger())

		err := uc.Delete(authedCtx("u1"), "card-1")
		assertInternalChain(t, err, "usecase: card: delete: repo delete")
		require.ErrorIs(t, err, deleteErr)
	})
}

func TestCardUsecase_Delete_NotFoundMasksExistence(t *testing.T) {
	t.Parallel()

	uc := NewCardUsecase(&mockCardRepository{findErr: repository.ErrNotFound},
		&mockCardgroupRepoForCard{},
		newTestLogger(),
	)

	err := uc.Delete(authedCtx("u1"), "missing")
	assertValidationError(t, err, "id", "card not found")
}

func TestCardUsecase_ListCardsByCardgroupConnection_Anonymous(t *testing.T) {
	t.Parallel()
	uc := NewCardUsecase(&mockCardRepository{}, &mockCardgroupRepoForCard{}, newTestLogger())
	_, err := uc.ListCardsByCardgroupConnection(anonCtx(), CardConnectionInput{CardgroupID: "cg1"})
	assertUnauthenticated(t, err)
}

func TestCardUsecase_ListCardsByCardgroupConnection_NonOwner(t *testing.T) {
	t.Parallel()
	uc := NewCardUsecase(&mockCardRepository{},
		&mockCardgroupRepoForCard{findResult: &domain.Cardgroup{ID: domain.CardgroupID("cg1"), OwnerID: "u1"}},
		newTestLogger(),
	)
	_, err := uc.ListCardsByCardgroupConnection(authedCtx("u2"), CardConnectionInput{CardgroupID: "cg1"})
	assertValidationError(t, err, "cardgroupId", "cardgroup not found")
}

const cardCursorID = "abcdef12-3456-789a-bcde-123456789abc"

func TestCardUsecase_ListCardsByCardgroupConnection_AfterWithoutFirst(t *testing.T) {
	t.Parallel()
	cardRepo := &mockCardRepository{}
	uc := NewCardUsecase(cardRepo,
		&mockCardgroupRepoForCard{findResult: &domain.Cardgroup{ID: domain.CardgroupID("cg1"), OwnerID: "u1"}},
		newTestLogger(),
	)
	after := idCursor(cardCursorID)
	_, err := uc.ListCardsByCardgroupConnection(authedCtx("u1"), CardConnectionInput{
		CardgroupID: "cg1",
		After:       after,
	})
	assertValidationError(t, err, "after", "after requires first")
	if cardRepo.capturedFindPage.first != 0 || cardRepo.capturedFindPage.after != nil {
		t.Fatalf("page query must not run, got %+v", cardRepo.capturedFindPage)
	}
}

func TestCardUsecase_ListCardsByCardgroupConnection_FindPageError_Wrapped(t *testing.T) {
	t.Parallel()

	cardRepo := &mockCardRepository{findPageErr: errors.New("db down")}
	cgRepo := &mockCardgroupRepoForCard{findResult: &domain.Cardgroup{ID: "cg1", OwnerID: "u1"}}
	uc := NewCardUsecase(cardRepo, cgRepo, newTestLogger())

	_, err := uc.ListCardsByCardgroupConnection(authedCtx("u1"), CardConnectionInput{CardgroupID: "cg1"})
	assertInternalChain(t, err, "usecase: card: list by cardgroup: find page")
	require.ErrorIs(t, err, cardRepo.findPageErr)
}

func TestCardUsecase_ListCardsByCardgroupConnection_DefaultsAndPaging(t *testing.T) {
	t.Parallel()

	rows := make([]*domain.Card, 21)
	for i := range rows {
		rows[i] = &domain.Card{ID: fmt.Sprintf("00000000-0000-4000-8000-%012d", i), CardgroupID: domain.CardgroupID("cg1")}
	}
	cardRepo := &mockCardRepository{findPageRows: rows, findPageTotal: 50}
	uc := NewCardUsecase(cardRepo,
		&mockCardgroupRepoForCard{findResult: &domain.Cardgroup{ID: domain.CardgroupID("cg1"), OwnerID: "u1"}},
		newTestLogger(),
	)

	out, err := uc.ListCardsByCardgroupConnection(authedCtx("u1"), CardConnectionInput{
		CardgroupID: "cg1",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(out.Items) != 20 {
		t.Fatalf("expected 20 cards after trim, got %d", len(out.Items))
	}
	if !out.HasNext {
		t.Fatal("expected HasNext=true")
	}
	if out.HasPrev {
		t.Fatal("expected HasPrev=false on first page")
	}
	if total := mustCountTotal(t, out.CountTotal); total != 50 {
		t.Fatalf("expected TotalCount=50, got %d", total)
	}
	require.Equal(t, "00000000-0000-4000-8000-000000000000", out.StartCur)
	require.Equal(t, "00000000-0000-4000-8000-000000000019", out.EndCur)
	if cardRepo.capturedFindPage.first != 21 {
		t.Fatalf("expected repo.first=21, got %d", cardRepo.capturedFindPage.first)
	}
}

func intPtr(v int) *int { return &v }

func TestCardUsecase_ResolveCursor_MalformedV1_ReturnsBadUserInput(t *testing.T) {
	t.Parallel()

	uc := NewCardUsecase(&mockCardRepository{},
		&mockCardgroupRepoForCard{findResult: &domain.Cardgroup{ID: domain.CardgroupID("cg1"), OwnerID: "u1"}},
		newTestLogger(),
	)
	malformed := &PageCursor{Malformed: true}
	_, err := uc.(*cardUsecase).resolveCardCursor(
		malformed, cardOrdering, "after",
	)
	assertValidationError(t, err, "after", "")
}

func TestCardUsecase_ResolveCursor_NonUUIDID_ReturnsBadUserInput(t *testing.T) {
	t.Parallel()

	for _, id := range []string{"abc", "urn:uuid:" + cardCursorID, "{" + cardCursorID + "}"} {
		assertRejectedCardCursor(t, orderedCursor(id, cardOrdering, "2026-07-20T01:02:03Z,4"), "invalid cursor")
	}
}

func assertRejectedCardCursor(t *testing.T, after *PageCursor, message string) {
	t.Helper()
	repo := &mockCardRepository{
		countFn: func(context.Context, string, *string) (int64, error) {
			t.Fatal("unexpected CountByCardgroup call")
			return 0, nil
		},
	}
	uc := NewCardUsecase(repo, &mockCardgroupRepoForCard{findResult: &domain.Cardgroup{ID: "cg1", OwnerID: "u1"}}, newTestLogger())
	assertValidationError(t, listCardsWithCursor(uc, after), "after", message)
	require.Zero(t, repo.findByIDCalls)
	require.Empty(t, repo.capturedFindPage.cardgroupID)
}

// A mismatched cursor could compare a key against the wrong column.
func TestCardUsecase_ResolveCursor_V2OrderingMismatch_Rejected(t *testing.T) {
	t.Parallel()

	repo := &mockCardRepository{}
	uc := NewCardUsecase(repo,
		&mockCardgroupRepoForCard{findResult: &domain.Cardgroup{ID: domain.CardgroupID("cg1"), OwnerID: "u1"}},
		newTestLogger(),
	)
	v2 := orderedCursor(cardCursorID, PageOrdering{OrderBy: "updated_at", Direction: "DESC"}, "2026-07-20T00:00:00Z")
	_, err := uc.(*cardUsecase).resolveCardCursor(
		v2, cardOrdering, "after",
	)
	assertValidationError(t, err, "after", "cursor does not match the requested ordering")
}

func TestCardUsecase_ResolveCursor_UnorderedCursor_Rejected(t *testing.T) {
	t.Parallel()
	assertRejectedCardCursor(t, idCursor(cardCursorID), "cursor does not match the requested ordering")
}

func TestCardUsecase_ResolveCursor_PreviousIDOrdering_Rejected(t *testing.T) {
	t.Parallel()
	assertRejectedCardCursor(t, orderedCursor(cardCursorID, PageOrdering{OrderBy: "id", Direction: "ASC"}, ""), "cursor does not match the requested ordering")
}

func TestCardUsecase_ResolveCursor_MalformedKey_ReturnsBadUserInput(t *testing.T) {
	t.Parallel()
	const stamp = "2026-07-20T01:02:03.123456Z"
	for _, key := range []string{"", stamp, "bad,4", stamp + ",bad", stamp + ",99999999999"} {
		t.Run(key, func(t *testing.T) {
			assertRejectedCardCursor(t, orderedCursor(cardCursorID, cardOrdering, key), "invalid cursor")
		})
	}
}

func decodeJSONRecords(t *testing.T, data []byte) []map[string]any {
	t.Helper()
	var records []map[string]any
	for _, line := range bytes.Split(bytes.TrimSpace(data), []byte("\n")) {
		if len(line) == 0 {
			continue
		}
		var rec map[string]any
		if err := json.Unmarshal(line, &rec); err != nil {
			t.Fatalf("decode log line %q: %v", line, err)
		}
		records = append(records, rec)
	}
	return records
}

func TestCardUsecase_Create_Duplicate(t *testing.T) {
	t.Parallel()

	fixture := &domain.Card{ID: "fixture-id", CardgroupID: domain.CardgroupID("cg1"), CardFace: domain.CardFace{Front: domain.CardText("hello"), Back: domain.CardText("fixture-back")}}
	cardRepo := &mockCardRepository{
		createErr:                     repository.ErrCardDuplicateFront,
		findByCardgroupAndFrontResult: fixture,
	}
	cgRepo := &mockCardgroupRepoForCard{findResult: &domain.Cardgroup{ID: domain.CardgroupID("cg1"), OwnerID: "u1"}}
	uc := NewCardUsecase(cardRepo, cgRepo, newTestLogger())

	got, err := uc.Create(authedCtx("u1"), CreateCardInput{CardgroupID: "cg1", Front: "  hello  ", Back: "world"})
	if err != nil {
		t.Fatalf("expected nil error (duplicate is data, not error), got %v", err)
	}
	if got.Card != nil {
		t.Fatalf("expected outcome.Card to be nil on duplicate, got %+v", got.Card)
	}
	if got.Duplicate == nil {
		t.Fatal("expected outcome.Duplicate to be non-nil on duplicate-front collision")
	}
	if got.Duplicate.ExistingID != "fixture-id" {
		t.Errorf("expected outcome.Duplicate.ExistingID=%q, got %q", "fixture-id", got.Duplicate.ExistingID)
	}
	if got.Duplicate.ExistingBack != "fixture-back" {
		t.Errorf("expected outcome.Duplicate.ExistingBack=%q, got %q", "fixture-back", got.Duplicate.ExistingBack)
	}

	if cardRepo.findByCardgroupAndFrontCalledWithCardgroupID != "cg1" {
		t.Errorf("expected FindByCardgroupAndFront cardgroupID=%q, got %q",
			"cg1", cardRepo.findByCardgroupAndFrontCalledWithCardgroupID)
	}
	if cardRepo.findByCardgroupAndFrontCalledWithFront != "hello" {
		t.Errorf("expected FindByCardgroupAndFront front=%q (trimmed), got %q",
			"hello", cardRepo.findByCardgroupAndFrontCalledWithFront)
	}
}

func TestCardUsecase_Create_DuplicateLookupRace(t *testing.T) {
	t.Parallel()
	const wantCardgroupID = "cg-test-id"

	cardRepo := &mockCardRepository{
		createErr:                  repository.ErrCardDuplicateFront,
		findByCardgroupAndFrontErr: eris.New("db: connection reset"),
	}
	cgRepo := &mockCardgroupRepoForCard{findResult: &domain.Cardgroup{ID: domain.CardgroupID(wantCardgroupID), OwnerID: "u1"}}
	uc := NewCardUsecase(cardRepo, cgRepo, newTestLogger())

	_, err := uc.Create(authedCtx("u1"), CreateCardInput{CardgroupID: wantCardgroupID, Front: "hello", Back: "world"})
	assertInternalChain(t, err, "usecase: card: lookup duplicate after 23505")
}

// The duplicate can disappear between the failed INSERT and the subsequent SELECT.
func TestCardUsecase_Create_DuplicateLookupRace_RowVanished(t *testing.T) {
	t.Parallel()
	const wantCardgroupID = "cg-vanished-id"

	cardRepo := &mockCardRepository{
		createErr:                  repository.ErrCardDuplicateFront,
		findByCardgroupAndFrontErr: repository.ErrNotFound,
	}
	cgRepo := &mockCardgroupRepoForCard{findResult: &domain.Cardgroup{ID: domain.CardgroupID(wantCardgroupID), OwnerID: "u1"}}
	uc := NewCardUsecase(cardRepo, cgRepo, newTestLogger())

	_, err := uc.Create(authedCtx("u1"), CreateCardInput{CardgroupID: wantCardgroupID, Front: "hello", Back: "world"})
	// The standard library sentinel has no stack trace of its own.
	assertInternalChain(t, err, "usecase: card: lookup duplicate after 23505")
}

func TestCardUsecase_Create_DuplicateLookupCancelled(t *testing.T) {
	t.Parallel()
	const wantCardgroupID = "cg-cancelled-id"

	cardRepo := &mockCardRepository{
		createErr:                  repository.ErrCardDuplicateFront,
		findByCardgroupAndFrontErr: context.Canceled,
	}
	cgRepo := &mockCardgroupRepoForCard{findResult: &domain.Cardgroup{ID: domain.CardgroupID(wantCardgroupID), OwnerID: "u1"}}
	uc := NewCardUsecase(cardRepo, cgRepo, newTestLogger())

	_, err := uc.Create(authedCtx("u1"), CreateCardInput{CardgroupID: wantCardgroupID, Front: "hello", Back: "world"})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected errors.Is(err, context.Canceled), got %v", err)
	}
	// errors.Is also matches wrapped cancellation errors.
	if err != context.Canceled {
		t.Fatalf("expected unwrapped context.Canceled (identity pinned), got %v", err)
	}
}

func strPtr(s string) *string { return &s }

func TestCardUsecase_ListCardsByCardgroupConnection_SearchPassthrough(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name        string
		searchInput *string
		wantSearch  *string
	}{
		{
			name:        "nil search is forwarded as nil",
			searchInput: nil,
			wantSearch:  nil,
		},
		{
			name:        "non-empty search string is forwarded unchanged",
			searchInput: strPtr("apple"),
			wantSearch:  strPtr("apple"),
		},
		{
			name:        "empty string is normalized to nil",
			searchInput: strPtr(""),
			wantSearch:  nil,
		},
		{
			name:        "whitespace-only string is normalized to nil",
			searchInput: strPtr("   "),
			wantSearch:  nil,
		},
		{
			name:        "leading and trailing spaces are trimmed",
			searchInput: strPtr("  apple  "),
			wantSearch:  strPtr("apple"),
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			cardRepo := &mockCardRepository{
				findPageRows:  []*domain.Card{},
				findPageTotal: 0,
			}
			cgRepo := &mockCardgroupRepoForCard{
				findResult: &domain.Cardgroup{ID: domain.CardgroupID("cg1"), OwnerID: "u1"},
			}
			uc := NewCardUsecase(cardRepo, cgRepo, newTestLogger())

			_, err := uc.ListCardsByCardgroupConnection(authedCtx("u1"), CardConnectionInput{
				CardgroupID: "cg1",
				Search:      tc.searchInput,
			})
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			got := cardRepo.capturedFindPage.search
			if tc.wantSearch == nil {
				if got != nil {
					t.Fatalf("expected search=nil, got %q", *got)
				}
				return
			}
			if got == nil {
				t.Fatalf("expected search=%q, got nil", *tc.wantSearch)
			}
			if *got != *tc.wantSearch {
				t.Fatalf("expected search=%q, got %q", *tc.wantSearch, *got)
			}
		})
	}
}

func TestCardUsecase_ListCardsByCardgroupConnection_CountError(t *testing.T) {
	t.Parallel()
	failure := errors.New("count failed")
	for _, cause := range []error{failure, context.Canceled, context.DeadlineExceeded} {
		t.Run(cause.Error(), func(t *testing.T) {
			calls := 0
			repo := &mockCardRepository{countFn: func(ctx context.Context, id string, search *string) (int64, error) {
				calls++
				require.Equal(t, "cg1", id)
				require.Equal(t, strPtr("apple"), search)
				require.Equal(t, t.Context(), ctx)
				return 0, cause
			}}
			uc := NewCardUsecase(repo, &mockCardgroupRepoForCard{findResult: &domain.Cardgroup{ID: "cg1", OwnerID: "u1"}}, newTestLogger())
			out, err := uc.ListCardsByCardgroupConnection(authedCtx("u1"), CardConnectionInput{CardgroupID: "cg1", Search: strPtr(" apple ")})
			require.NoError(t, err)
			require.Zero(t, calls)
			_, err = out.CountTotal(t.Context())
			require.Equal(t, 1, calls)
			if cause == failure {
				require.ErrorIs(t, err, cause)
				require.ErrorContains(t, err, "usecase: card: list by cardgroup: count")
			} else {
				require.Equal(t, cause, err)
			}
		})
	}
}
