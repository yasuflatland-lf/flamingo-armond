package usecase

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/rotisserie/eris"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"backend/internal/cursor"
	"backend/internal/domain"
	"backend/internal/repository"
)

type mockCardRepository struct {
	findResult         *domain.Card
	findErr            error
	createErr          error
	capturedCreate     *domain.Card
	updateResult       *domain.Card
	updateErr          error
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

	findPageRows  []*domain.Card
	findPageTotal int64
	findPageErr   error
	// captured arguments from the most recent FindPageByCardgroup call.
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
func (m *mockCardRepository) FindByIDForUpdateTx(_ context.Context, _ *gorm.DB, _ string) (*domain.Card, error) {
	m.findForUpdateCalls++
	return m.findResult, m.findErr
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
) ([]*domain.Card, int64, error) {
	m.capturedFindPage.cardgroupID = cardgroupID
	m.capturedFindPage.after = after
	m.capturedFindPage.first = first
	m.capturedFindPage.search = search
	return m.findPageRows, m.findPageTotal, m.findPageErr
}

type mockUserCardFSRSRepository struct {
	byCardID  map[string]*domain.UserCardFSRS
	findErr   error
	upserted  *domain.UserCardFSRS
	upsertErr error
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

func (m *mockUserCardFSRSRepository) FindByUserAndCardIDsTx(_ context.Context, _ *gorm.DB, _ string, ids []string) (map[string]*domain.UserCardFSRS, error) {
	return m.FindByUserAndCardIDs(context.Background(), "", ids)
}

func (m *mockUserCardFSRSRepository) UpsertTx(_ context.Context, _ *gorm.DB, u *domain.UserCardFSRS) error {
	if m.upsertErr != nil {
		return m.upsertErr
	}
	cp := *u
	m.upserted = &cp
	return nil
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
			name:        "non owner",
			ctx:         authedCtx("u2"),
			cardgroup:   &domain.Cardgroup{ID: domain.CardgroupID("cg1"), OwnerID: "u1"},
			input:       CreateCardInput{CardgroupID: "cg1", Front: "front", Back: "back"},
			wantErrCode: "UNAUTHENTICATED",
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

// A cardgroup deleted between the authorizeCardgroupOrBadInput gate and the
// insert surfaces from the repo as ErrCardCardgroupNotFound (FK 23503) and must
// map to the gate's own validation error on "cardgroupId", not an INTERNAL
// chain.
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
		_, err := uc.Update(authedCtx("u2"), "card1", UpdateCardInput{Front: ptr("new")})
		assertUnauthenticated(t, err)
	})

	t.Run("valid partial update", func(t *testing.T) {
		t.Parallel()
		newFront := "new front"
		// Isolated fixture: a parallel sibling sub-test ("non owner") also
		// receives the outer `existing` via its mock, so writing through that
		// shared pointer would race under -race.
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
		// Route-through guard: UpdateFront must have mutated the aggregate before
		// patch derivation. A regression that bypassed UpdateFront would leave
		// existingFront.Front at its initial value.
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
		// Route-through guard: UpdateBack must have mutated the aggregate before
		// patch derivation.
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

// TestCardUsecase_Update_DuplicateFront_ValidationError pins the rename-onto-an
// -existing-front case to the validation channel: the repository's
// ErrCardDuplicateFront must surface as a field-level error on "front"
// (BAD_USER_INPUT once the resolver converts it), never as an INTERNAL wrap.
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

func TestCardUsecase_Update_NotFoundMasksExistence(t *testing.T) {
	t.Parallel()

	uc := NewCardUsecase(&mockCardRepository{findErr: repository.ErrNotFound},
		&mockCardgroupRepoForCard{},
		newTestLogger(),
	)

	_, err := uc.Update(authedCtx("u1"), "missing", UpdateCardInput{})
	assertUnauthenticated(t, err)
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
		assertUnauthenticated(t, err)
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
	assertUnauthenticated(t, err)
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
	assertUnauthenticated(t, err)
}

// TestCardUsecase_ListCardsByCardgroupConnection_AfterWithoutFirst pins the
// resolveRelayPage wiring: a resolvable after cursor with no first is rejected
// with BAD_USER_INPUT on "after" and the page query never runs.
func TestCardUsecase_ListCardsByCardgroupConnection_AfterWithoutFirst(t *testing.T) {
	t.Parallel()
	cardRepo := &mockCardRepository{}
	uc := NewCardUsecase(cardRepo,
		&mockCardgroupRepoForCard{findResult: &domain.Cardgroup{ID: domain.CardgroupID("cg1"), OwnerID: "u1"}},
		newTestLogger(),
	)
	after := cursor.Encode("card-abc")
	_, err := uc.ListCardsByCardgroupConnection(authedCtx("u1"), CardConnectionInput{
		CardgroupID: "cg1",
		After:       &after,
	})
	assertValidationError(t, err, "after", "after requires first")
	if cardRepo.capturedFindPage.first != 0 || cardRepo.capturedFindPage.after != nil {
		t.Fatalf("page query must not run, got %+v", cardRepo.capturedFindPage)
	}
}

func TestCardUsecase_ListCardsByCardgroupConnection_DefaultsAndPaging(t *testing.T) {
	t.Parallel()

	// Mock returns first+1 (=21) rows, signalling another page exists.
	rows := make([]*domain.Card, 21)
	for i := range rows {
		rows[i] = &domain.Card{ID: fmt.Sprintf("card-%02d", i), CardgroupID: domain.CardgroupID("cg1")}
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
	if len(out.Cards) != 20 {
		t.Fatalf("expected 20 cards after trim, got %d", len(out.Cards))
	}
	if !out.HasNext {
		t.Fatal("expected HasNext=true")
	}
	if out.HasPrev {
		t.Fatal("expected HasPrev=false on first page")
	}
	if out.TotalCount != 50 {
		t.Fatalf("expected TotalCount=50, got %d", out.TotalCount)
	}
	if out.StartCur != "card-00" {
		t.Fatalf("expected StartCur=card-00, got %q", out.StartCur)
	}
	if out.EndCur != "card-19" {
		t.Fatalf("expected EndCur=card-19, got %q", out.EndCur)
	}
	// The repository must have been asked for first+1 = 21 rows.
	if cardRepo.capturedFindPage.first != 21 {
		t.Fatalf("expected repo.first=21, got %d", cardRepo.capturedFindPage.first)
	}
}

func intPtr(v int) *int { return &v }

// TestCardUsecase_ResolveCursor_MalformedV1_ReturnsBadUserInput verifies that
// a "v1:" envelope with an invalid base64 payload is rejected with
// BAD_USER_INPUT. The cursor decode failure must not surface as INTERNAL.
func TestCardUsecase_ResolveCursor_MalformedV1_ReturnsBadUserInput(t *testing.T) {
	t.Parallel()

	uc := NewCardUsecase(&mockCardRepository{},
		&mockCardgroupRepoForCard{findResult: &domain.Cardgroup{ID: domain.CardgroupID("cg1"), OwnerID: "u1"}},
		newTestLogger(),
	)
	malformed := "v1:!!!not-base64!!!"
	_, err := uc.(*cardUsecase).resolveCardCursor(
		&malformed, cardIDOrdering(), "after",
	)
	assertValidationError(t, err, "after", "")
}

// cardIDOrdering is the fixed ordering used by card connections.
func cardIDOrdering() PageOrdering {
	return PageOrdering{
		OrderBy:   "id",
		Direction: string(repository.SortAsc),
	}
}

// TestCardUsecase_ResolveCursor_V2OrderingMismatch_Rejected pins the ordering
// guard on the card connection. Card cursors are v2 now, so a decodable v2
// envelope is no longer rejected on sight — but one taken under a different
// column or direction than the request resolved to must still be
// BAD_USER_INPUT, or its captured key would be compared against a column it
// never described. Card connections are fixed at (id, ASC) and resolveCardCursor
// makes no repository call, so the rejection comes from requireCursorOrdering
// alone.
func TestCardUsecase_ResolveCursor_V2OrderingMismatch_Rejected(t *testing.T) {
	t.Parallel()

	repo := &mockCardRepository{}
	uc := NewCardUsecase(repo,
		&mockCardgroupRepoForCard{findResult: &domain.Cardgroup{ID: domain.CardgroupID("cg1"), OwnerID: "u1"}},
		newTestLogger(),
	)
	v2 := cursor.EncodeV2(cursor.Payload{
		ID:        "card-abc",
		OrderBy:   "updated_at",
		Direction: "DESC",
		OrderKey:  "2026-07-20T00:00:00Z",
	})
	_, err := uc.(*cardUsecase).resolveCardCursor(
		&v2, cardIDOrdering(), "after",
	)
	assertValidationError(t, err, "after", "cursor does not match the requested ordering")
}

// TestCardUsecase_ResolveCursor_V1EncodedID verifies that a v1 encoded cursor
// decodes to the raw ID and proceeds without error (the fixed ID ordering needs
// no DB lookup).
func TestCardUsecase_ResolveCursor_V1EncodedID(t *testing.T) {
	t.Parallel()

	uc := NewCardUsecase(&mockCardRepository{},
		&mockCardgroupRepoForCard{findResult: &domain.Cardgroup{ID: domain.CardgroupID("cg1"), OwnerID: "u1"}},
		newTestLogger(),
	)
	// "v1:" + base64.RawURLEncoding.EncodeToString([]byte("card-abc")) == "v1:Y2FyZC1hYmM"
	encoded := "v1:Y2FyZC1hYmM"
	c, err := uc.(*cardUsecase).resolveCardCursor(
		&encoded, cardIDOrdering(), "after",
	)
	if err != nil {
		t.Fatalf("unexpected error for v1 encoded cursor: %v", err)
	}
	if c == nil {
		t.Fatal("expected non-nil cursor, got nil")
	}
	if c.ID != "card-abc" {
		t.Fatalf("expected decoded ID=card-abc, got %q", c.ID)
	}
}

// decodeJSONRecords parses newline-delimited JSON log lines from buf.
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

// TestCardUsecase_Create_Duplicate verifies that the (cardgroup_id, front)
// unique-index collision is surfaced via outcome.Duplicate as a typed value,
// not as an error. The usecase returns the existing card's identity as
// data so the resolver maps it to the GraphQL `CardDuplicateFrontError` union variant.
func TestCardUsecase_Create_Duplicate(t *testing.T) {
	t.Parallel()

	fixture := &domain.Card{ID: "fixture-id", CardgroupID: domain.CardgroupID("cg1"), CardFace: domain.CardFace{Front: domain.CardText("hello"), Back: domain.CardText("fixture-back")}}
	cardRepo := &mockCardRepository{
		createErr:                     repository.ErrCardDuplicateFront,
		findByCardgroupAndFrontResult: fixture,
	}
	cgRepo := &mockCardgroupRepoForCard{findResult: &domain.Cardgroup{ID: domain.CardgroupID("cg1"), OwnerID: "u1"}}
	uc := NewCardUsecase(cardRepo, cgRepo, newTestLogger())

	// Submit with surrounding whitespace to regression-guard the TrimSpace contract.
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

	// Verify FindByCardgroupAndFront was called with the trimmed front and correct cardgroupID.
	if cardRepo.findByCardgroupAndFrontCalledWithCardgroupID != "cg1" {
		t.Errorf("expected FindByCardgroupAndFront cardgroupID=%q, got %q",
			"cg1", cardRepo.findByCardgroupAndFrontCalledWithCardgroupID)
	}
	if cardRepo.findByCardgroupAndFrontCalledWithFront != "hello" {
		t.Errorf("expected FindByCardgroupAndFront front=%q (trimmed), got %q",
			"hello", cardRepo.findByCardgroupAndFrontCalledWithFront)
	}
}

// Two race-path tests exist: TestCardUsecase_Create_DuplicateLookupRace tests the
// "unrelated DB error" branch; TestCardUsecase_Create_DuplicateLookupRace_RowVanished
// tests the actual documented race — the duplicate row vanished before the lookup
// (repository.ErrNotFound, a stdlib sentinel). The latter proves that production's
// eris.Wrap at the call site makes the error_chain rich even for stdlib sentinels.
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
	// Load-bearing: eris.Wrap at the call site must produce a rich chain even for external errors.
	assertInternalChain(t, err, "usecase: card: lookup duplicate after 23505")
}

// TestCardUsecase_Create_DuplicateLookupRace_RowVanished exercises the documented
// race scenario: the duplicate row disappears between the failed INSERT and the
// subsequent SELECT, causing FindByCardgroupAndFront to return repository.ErrNotFound
// (a stdlib errors.New sentinel). The load-bearing assertion is that production's
// eris.Wrap at the call site constructs a rich chain even when the underlying error
// is a stdlib sentinel.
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
	// Load-bearing: eris.Wrap in production must produce a rich chain even when
	// the wrapped error is a stdlib sentinel (no stack of its own).
	assertInternalChain(t, err, "usecase: card: lookup duplicate after 23505")
}

// TestCardUsecase_Create_DuplicateLookupCancelled pins the context-cancellation
// identity of the duplicate-front re-lookup. When FindByCardgroupAndFront is
// cancelled, the shared recoverDuplicateFront helper must return the bare
// context.Canceled unwrapped — not an eris.Wrap of it — so the identity survives to
// the caller. errors.Is is too weak on its own (it holds even through an eris chain),
// so the load-bearing check is the bare err == context.Canceled equality. This
// regression-guards the recovery drift that previously wrapped the lookup error at
// this call site (unlike the master-card path, which already pinned the identity).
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
	// Load-bearing: the identity must be preserved unwrapped, not buried in an eris
	// chain, so a caller relying on == context.Canceled still matches.
	if err != context.Canceled {
		t.Fatalf("expected unwrapped context.Canceled (identity pinned), got %v", err)
	}
}

// strPtr returns a pointer to s. Helper used by search passthrough tests.
func strPtr(s string) *string { return &s }

// TestCardUsecase_ListCardsByCardgroupConnection_SearchPassthrough verifies that
// the usecase normalizes the Search field before forwarding to the repository:
//   - nil stays nil (no filter)
//   - a non-empty, non-whitespace string is passed trimmed
//   - empty string is normalized to nil (no filter)
//   - whitespace-only string is normalized to nil (no filter)
//   - a string with leading/trailing spaces is trimmed before forwarding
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
