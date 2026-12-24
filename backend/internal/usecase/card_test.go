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
	"pgregory.net/rapid"

	"backend/internal/domain"
	"backend/internal/repository"
	"backend/internal/usecase/ucerr"
)

type mockCardRepository struct {
	foundID            domain.CardID
	updatedID          domain.CardID
	lockedCardID       domain.CardID
	lockedGroupID      domain.CardgroupID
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
	capturedDeleteIDs []domain.CardID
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

func (m *mockCardRepository) FindByID(_ context.Context, id domain.CardID) (*domain.Card, error) {
	m.foundID = id
	m.findByIDCalls++
	return m.findResult, m.findErr
}
func (m *mockCardRepository) LockSwipeTargetTx(_ context.Context, _ repository.Tx, cardID domain.CardID, groupID domain.CardgroupID, _ domain.UserID) (repository.SwipeTarget, error) {
	m.lockedCardID, m.lockedGroupID = cardID, groupID
	m.findForUpdateCalls++
	if m.findErr != nil {
		return repository.SwipeTarget{}, m.findErr
	}
	return repository.SwipeTarget{CardID: m.findResult.ID, CardgroupID: m.findResult.CardgroupID}, nil
}
func (m *mockCardRepository) DeleteByIDs(_ context.Context, ownerID domain.UserID, ids []domain.CardID) (int64, error) {
	m.deleteByIDsCalls++
	m.capturedDeleteOwn = string(ownerID)
	m.capturedDeleteIDs = append([]domain.CardID(nil), ids...)
	return m.deleteByIDsResult, m.deleteByIDsErr
}
func (m *mockCardRepository) Create(_ context.Context, card *domain.Card) error {
	m.capturedCreate = card
	return m.createErr
}
func (m *mockCardRepository) FindByCardgroupAndFront(_ context.Context, cardgroupID domain.CardgroupID, front string) (*domain.Card, error) {
	m.findByCardgroupAndFrontCalledWithCardgroupID = string(cardgroupID)
	m.findByCardgroupAndFrontCalledWithFront = front
	return m.findByCardgroupAndFrontResult, m.findByCardgroupAndFrontErr
}
func (m *mockCardRepository) Update(_ context.Context, id domain.CardID, patch repository.CardUpdate) (*domain.Card, error) {
	m.updatedID = id
	m.updateCalls++
	m.capturedPatch = patch
	return m.updateResult, m.updateErr
}
func (m *mockCardRepository) Delete(_ context.Context, id domain.CardID) error {
	m.deleteCalls = append(m.deleteCalls, string(id))
	return m.deleteErr
}
func (m *mockCardRepository) FindPageByCardgroup(
	_ context.Context,
	cardgroupID domain.CardgroupID,
	after *repository.CardCursor,
	first int,
	search *string,
) ([]*domain.Card, error) {
	m.capturedFindPage.cardgroupID = string(cardgroupID)
	m.capturedFindPage.after = after
	m.capturedFindPage.first = first
	m.capturedFindPage.search = search
	return m.findPageRows, m.findPageErr
}

func (m *mockCardRepository) CountByCardgroup(ctx context.Context, cardgroupID domain.CardgroupID, search *string) (int64, error) {
	if m.countFn != nil {
		return m.countFn(ctx, string(cardgroupID), search)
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

func (m *mockCardgroupRepoForCard) FindByID(_ context.Context, _ domain.CardgroupID) (*domain.Cardgroup, error) {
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
			input:       CreateCardInput{CardgroupID: testCardgroupID, Front: "front", Back: "back"},
			wantErrCode: "UNAUTHENTICATED",
		},
		{
			name:         "missing cardgroup",
			ctx:          authedCtx("u1"),
			cardgroupErr: repository.ErrNotFound,
			input:        CreateCardInput{CardgroupID: testCardgroupID, Front: "front", Back: "back"},
			wantErrCode:  "BAD_USER_INPUT",
			wantErrField: "cardgroupId",
		},
		{
			name:         "non owner",
			ctx:          authedCtx("u2"),
			cardgroup:    &domain.Cardgroup{ID: domain.CardgroupID(testCardgroupID), OwnerID: "u1"},
			input:        CreateCardInput{CardgroupID: testCardgroupID, Front: "front", Back: "back"},
			wantErrCode:  "BAD_USER_INPUT",
			wantErrField: "cardgroupId",
		},
		{
			name:          "success trims",
			ctx:           authedCtx("u1"),
			cardgroup:     &domain.Cardgroup{ID: domain.CardgroupID(testCardgroupID), OwnerID: "u1"},
			input:         CreateCardInput{CardgroupID: testCardgroupID, Front: " front ", Back: " back "},
			wantCreatedID: testCardgroupID,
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
		cardgroupRepo: &mockCardgroupRepoForCard{findResult: &domain.Cardgroup{ID: testCardgroupID, OwnerID: "u1"}},
		logger:        newTestLogger(),
	}

	_, err := uc.Create(authedCtx("u1"), CreateCardInput{CardgroupID: testCardgroupID, Front: "front", Back: "back"})
	require.NoError(t, err)
	require.NotNil(t, cardRepo.capturedCreate)
	require.Equal(t, now.UTC(), cardRepo.capturedCreate.CreatedAt)
}

// Deleting the cardgroup between authorization and insertion can trigger a foreign key violation (23503).
func TestCardUsecase_Create_CardgroupDeletedValidation(t *testing.T) {
	t.Parallel()

	cardRepo := &mockCardRepository{createErr: repository.ErrCardCardgroupNotFound}
	cgRepo := &mockCardgroupRepoForCard{findResult: &domain.Cardgroup{ID: domain.CardgroupID(testCardgroupID), OwnerID: "u1"}}
	uc := NewCardUsecase(cardRepo, cgRepo, newTestLogger())

	_, err := uc.Create(authedCtx("u1"), CreateCardInput{
		CardgroupID: testCardgroupID,
		Front:       "front",
		Back:        "back",
	})
	assertValidationError(t, err, "cardgroupId", "cardgroup not found")
}

func TestCardUsecase_Update_NonOwnerAndPatch(t *testing.T) {
	t.Parallel()

	existing := &domain.Card{
		ID:          testCardID,
		CardgroupID: domain.CardgroupID(testCardgroupID),
		CardFace: domain.CardFace{
			Front: domain.CardText("old front"),
			Back:  domain.CardText("old back"),
		},
	}

	t.Run("non owner", func(t *testing.T) {
		t.Parallel()
		uc := NewCardUsecase(&mockCardRepository{findResult: existing},
			&mockCardgroupRepoForCard{findResult: &domain.Cardgroup{ID: domain.CardgroupID(testCardgroupID), OwnerID: "u1"}},
			newTestLogger(),
		)
		out, err := uc.Update(authedCtx("u2"), testCardID, UpdateCardInput{Front: ptr("new")})
		require.NoError(t, err)
		require.Equal(t, NewInputValidationInfo("id", "card not found"), out.Validation)
	})

	t.Run("valid partial update", func(t *testing.T) {
		t.Parallel()
		newFront := "new front"
		// Mutating the shared fixture would race with the parallel "non owner" subtest.
		existingFront := &domain.Card{
			ID:          testCardID,
			CardgroupID: domain.CardgroupID(testCardgroupID),
			CardFace: domain.CardFace{
				Front: domain.CardText("old front"),
				Back:  domain.CardText("old back"),
			},
		}
		cardRepo := &mockCardRepository{
			findResult:   existingFront,
			updateResult: &domain.Card{ID: testCardID, CardgroupID: domain.CardgroupID(testCardgroupID), CardFace: domain.CardFace{Front: domain.CardText(newFront), Back: "old back"}},
		}
		uc := NewCardUsecase(cardRepo,
			&mockCardgroupRepoForCard{findResult: &domain.Cardgroup{ID: domain.CardgroupID(testCardgroupID), OwnerID: "u1"}},
			newTestLogger(),
		)
		outcome, err := uc.Update(authedCtx("u1"), testCardID, UpdateCardInput{Front: ptr(" new front ")})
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
		if cardRepo.capturedPatch.Front == nil || *cardRepo.capturedPatch.Front != domain.CardText(newFront) {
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
			ID:          testCardID,
			CardgroupID: domain.CardgroupID(testCardgroupID),
			CardFace: domain.CardFace{
				Front: domain.CardText("old front"),
				Back:  domain.CardText("old back"),
			},
		}
		cardRepo := &mockCardRepository{
			findResult:   existingBack,
			updateResult: &domain.Card{ID: testCardID, CardgroupID: domain.CardgroupID(testCardgroupID), CardFace: domain.CardFace{Front: "old front", Back: domain.CardText(newBack)}},
		}
		uc := NewCardUsecase(cardRepo,
			&mockCardgroupRepoForCard{findResult: &domain.Cardgroup{ID: domain.CardgroupID(testCardgroupID), OwnerID: "u1"}},
			newTestLogger(),
		)
		outcome, err := uc.Update(authedCtx("u1"), testCardID, UpdateCardInput{Back: ptr(" new back ")})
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
		if cardRepo.capturedPatch.Back == nil || *cardRepo.capturedPatch.Back != domain.CardText(newBack) {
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

func TestCardUsecase_Update_RepoError_InfraChannel(t *testing.T) {
	t.Parallel()

	existing := &domain.Card{
		ID:          testCardID,
		CardgroupID: domain.CardgroupID(testCardgroupID),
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
		&mockCardgroupRepoForCard{findResult: &domain.Cardgroup{ID: domain.CardgroupID(testCardgroupID), OwnerID: "u1"}},
		newTestLogger(),
	)

	_, err := uc.Update(authedCtx("u1"), testCardID, UpdateCardInput{Front: ptr("new front")})

	if err == nil {
		t.Fatal("expected error from repo, got nil")
	}
	assertInternalChain(t, err, "usecase: card: update: repo update")
}

func TestCardUsecase_Update_DuplicateFront_ValidationError(t *testing.T) {
	t.Parallel()

	existing := &domain.Card{
		ID:          testCardID,
		CardgroupID: domain.CardgroupID(testCardgroupID),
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
		&mockCardgroupRepoForCard{findResult: &domain.Cardgroup{ID: domain.CardgroupID(testCardgroupID), OwnerID: "u1"}},
		newTestLogger(),
	)

	outcome, err := uc.Update(authedCtx("u1"), testCardID, UpdateCardInput{Front: ptr("color")})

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

	_, err := uc.Update(authedCtx("u1"), testCardID, UpdateCardInput{})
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

	out, err := uc.Update(authedCtx("u1"), testCardID, UpdateCardInput{})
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

			_, err := uc.Update(tc.ctx, testCardID, UpdateCardInput{})
			assertUnauthenticated(t, err)
			require.Zero(t, cards.findByIDCalls)
		})
		t.Run("Delete/"+tc.name, func(t *testing.T) {
			cards := &mockCardRepository{findErr: repository.ErrNotFound}
			uc := NewCardUsecase(cards, &mockCardgroupRepoForCard{}, newTestLogger())

			err := uc.Delete(tc.ctx, testCardID)
			assertUnauthenticated(t, err)
			require.Zero(t, cards.findByIDCalls)
			require.Empty(t, cards.deleteCalls)
		})
	}
}

func TestCardUsecase_Delete_Success(t *testing.T) {
	t.Parallel()

	cards := &mockCardRepository{findResult: &domain.Card{ID: testCardID, CardgroupID: testCardgroupID}}
	groups := &mockCardgroupRepoForCard{findResult: &domain.Cardgroup{ID: testCardgroupID, OwnerID: "u1"}}
	uc := NewCardUsecase(cards, groups, newTestLogger())

	require.NoError(t, uc.Delete(authedCtx("u1"), testCardID))
	require.Equal(t, []string{testCardID}, cards.deleteCalls)
}

func TestCardUsecase_Delete_Errors(t *testing.T) {
	t.Parallel()

	t.Run("non_owner", func(t *testing.T) {
		cards := &mockCardRepository{findResult: &domain.Card{ID: testCardID, CardgroupID: testCardgroupID}}
		groups := &mockCardgroupRepoForCard{findResult: &domain.Cardgroup{ID: testCardgroupID, OwnerID: "other"}}
		uc := NewCardUsecase(cards, groups, newTestLogger())

		err := uc.Delete(authedCtx("u1"), testCardID)
		assertValidationError(t, err, "id", "card not found")
		require.Empty(t, cards.deleteCalls)
	})

	t.Run("find", func(t *testing.T) {
		findErr := errors.New("read failed")
		cards := &mockCardRepository{findErr: findErr}
		uc := NewCardUsecase(cards, &mockCardgroupRepoForCard{}, newTestLogger())

		err := uc.Delete(authedCtx("u1"), testCardID)
		assertInternalChain(t, err, "usecase: card: delete: find by id")
		require.ErrorIs(t, err, findErr)
		require.Empty(t, cards.deleteCalls)
	})

	t.Run("delete", func(t *testing.T) {
		deleteErr := errors.New("write failed")
		cards := &mockCardRepository{findResult: &domain.Card{ID: testCardID, CardgroupID: testCardgroupID}, deleteErr: deleteErr}
		groups := &mockCardgroupRepoForCard{findResult: &domain.Cardgroup{ID: testCardgroupID, OwnerID: "u1"}}
		uc := NewCardUsecase(cards, groups, newTestLogger())

		err := uc.Delete(authedCtx("u1"), testCardID)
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

	err := uc.Delete(authedCtx("u1"), testCardID)
	assertValidationError(t, err, "id", "card not found")
}

func TestCardUsecase_ListCardsByCardgroupConnection_Anonymous(t *testing.T) {
	t.Parallel()
	uc := NewCardUsecase(&mockCardRepository{}, &mockCardgroupRepoForCard{}, newTestLogger())
	_, err := uc.ListCardsByCardgroupConnection(anonCtx(), CardConnectionInput{CardgroupID: testCardgroupID})
	assertUnauthenticated(t, err)
}

func TestCardUsecase_ListCardsByCardgroupConnection_NonOwner(t *testing.T) {
	t.Parallel()
	uc := NewCardUsecase(&mockCardRepository{},
		&mockCardgroupRepoForCard{findResult: &domain.Cardgroup{ID: domain.CardgroupID(testCardgroupID), OwnerID: "u1"}},
		newTestLogger(),
	)
	_, err := uc.ListCardsByCardgroupConnection(authedCtx("u2"), CardConnectionInput{CardgroupID: testCardgroupID})
	assertValidationError(t, err, "cardgroupId", "cardgroup not found")
}

const cardCursorID = "abcdef12-3456-789a-bcde-123456789abc"

func TestCardUsecase_ListCardsByCardgroupConnection_AfterWithoutFirst(t *testing.T) {
	t.Parallel()
	cardRepo := &mockCardRepository{}
	uc := NewCardUsecase(cardRepo,
		&mockCardgroupRepoForCard{findResult: &domain.Cardgroup{ID: domain.CardgroupID(testCardgroupID), OwnerID: "u1"}},
		newTestLogger(),
	)
	after := idCursor(cardCursorID)
	_, err := uc.ListCardsByCardgroupConnection(authedCtx("u1"), CardConnectionInput{
		CardgroupID: testCardgroupID,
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
	cgRepo := &mockCardgroupRepoForCard{findResult: &domain.Cardgroup{ID: testCardgroupID, OwnerID: "u1"}}
	uc := NewCardUsecase(cardRepo, cgRepo, newTestLogger())

	_, err := uc.ListCardsByCardgroupConnection(authedCtx("u1"), CardConnectionInput{CardgroupID: testCardgroupID})
	assertInternalChain(t, err, "usecase: card: list by cardgroup: find page")
	require.ErrorIs(t, err, cardRepo.findPageErr)
}

func TestCardUsecase_ListCardsByCardgroupConnection_DefaultsAndPaging(t *testing.T) {
	t.Parallel()

	rows := make([]*domain.Card, 21)
	for i := range rows {
		rows[i] = &domain.Card{ID: domain.CardID(fmt.Sprintf("00000000-0000-4000-8000-%012d", i)), CardgroupID: domain.CardgroupID(testCardgroupID)}
	}
	cardRepo := &mockCardRepository{findPageRows: rows, findPageTotal: 50}
	uc := NewCardUsecase(cardRepo,
		&mockCardgroupRepoForCard{findResult: &domain.Cardgroup{ID: domain.CardgroupID(testCardgroupID), OwnerID: "u1"}},
		newTestLogger(),
	)

	out, err := uc.ListCardsByCardgroupConnection(authedCtx("u1"), CardConnectionInput{
		CardgroupID: testCardgroupID,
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
		&mockCardgroupRepoForCard{findResult: &domain.Cardgroup{ID: domain.CardgroupID(testCardgroupID), OwnerID: "u1"}},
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
	uc := NewCardUsecase(repo, &mockCardgroupRepoForCard{findResult: &domain.Cardgroup{ID: testCardgroupID, OwnerID: "u1"}}, newTestLogger())
	assertValidationError(t, listCardsWithCursor(uc, after), "after", message)
	require.Zero(t, repo.findByIDCalls)
	require.Empty(t, repo.capturedFindPage.cardgroupID)
}

// A mismatched cursor could compare a key against the wrong column.
func TestCardUsecase_ResolveCursor_V2OrderingMismatch_Rejected(t *testing.T) {
	t.Parallel()

	repo := &mockCardRepository{}
	uc := NewCardUsecase(repo,
		&mockCardgroupRepoForCard{findResult: &domain.Cardgroup{ID: domain.CardgroupID(testCardgroupID), OwnerID: "u1"}},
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

	fixture := &domain.Card{ID: "fixture-id", CardgroupID: domain.CardgroupID(testCardgroupID), CardFace: domain.CardFace{Front: domain.CardText("hello"), Back: domain.CardText("fixture-back")}}
	cardRepo := &mockCardRepository{
		createErr:                     repository.ErrCardDuplicateFront,
		findByCardgroupAndFrontResult: fixture,
	}
	cgRepo := &mockCardgroupRepoForCard{findResult: &domain.Cardgroup{ID: domain.CardgroupID(testCardgroupID), OwnerID: "u1"}}
	uc := NewCardUsecase(cardRepo, cgRepo, newTestLogger())

	got, err := uc.Create(authedCtx("u1"), CreateCardInput{CardgroupID: testCardgroupID, Front: "  hello  ", Back: "world"})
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

	if cardRepo.findByCardgroupAndFrontCalledWithCardgroupID != testCardgroupID {
		t.Errorf("expected FindByCardgroupAndFront cardgroupID=%q, got %q",
			testCardgroupID, cardRepo.findByCardgroupAndFrontCalledWithCardgroupID)
	}
	if cardRepo.findByCardgroupAndFrontCalledWithFront != "hello" {
		t.Errorf("expected FindByCardgroupAndFront front=%q (trimmed), got %q",
			"hello", cardRepo.findByCardgroupAndFrontCalledWithFront)
	}
}

func TestCardUsecase_Create_DuplicateLookupRace(t *testing.T) {
	t.Parallel()
	const wantCardgroupID = testCardgroupID

	cardRepo := &mockCardRepository{
		createErr:                  repository.ErrCardDuplicateFront,
		findByCardgroupAndFrontErr: eris.New("db: connection reset"),
	}
	cgRepo := &mockCardgroupRepoForCard{findResult: &domain.Cardgroup{ID: domain.CardgroupID(wantCardgroupID), OwnerID: "u1"}}
	uc := NewCardUsecase(cardRepo, cgRepo, newTestLogger())

	_, err := uc.Create(authedCtx("u1"), CreateCardInput{CardgroupID: wantCardgroupID, Front: "hello", Back: "world"})
	assertInternalChain(t, err, "usecase: card: lookup duplicate after 23505")
}

func TestCardUsecase_Property_FaceValidationMatchesDomain(t *testing.T) {
	t.Parallel()
	faces := rapid.OneOf(
		rapid.StringMatching("[a-z]{1,20}"),
		rapid.StringMatching(" [a-z]{1,20} "),
		rapid.Just(""),
		rapid.Just("   "),
		rapid.Just("\u200b"),
		rapid.Just("a\x00b"),
		rapid.Just(strings.Repeat("a", domain.CardTextMax)),
		rapid.Just(strings.Repeat("a", domain.CardTextMax+1)),
	)
	invalidField := func(front, back *string) string {
		if front != nil {
			if _, err := domain.ParseCardFront(*front); err != nil {
				return "front"
			}
		}
		if back != nil {
			if _, err := domain.ParseCardBack(*back); err != nil {
				return "back"
			}
		}
		return ""
	}
	rapid.Check(t, func(t *rapid.T) {
		front := faces.Draw(t, "front")
		back := faces.Draw(t, "back")
		ctx := authedCtx("u1")
		createRepo := &mockCardRepository{}
		createUC := NewCardUsecase(createRepo, &mockCardgroupRepoForCard{
			findResult: &domain.Cardgroup{ID: testCardgroupID, OwnerID: "u1"},
		}, newTestLogger())

		_, err := createUC.Create(ctx, CreateCardInput{CardgroupID: testCardgroupID, Front: front, Back: back})
		if field := invalidField(&front, &back); field != "" {
			validation, ok := errors.AsType[*ucerr.ValidationError](err)
			require.True(t, ok)
			require.Equal(t, field, validation.Field)
			require.Nil(t, createRepo.capturedCreate)
		} else {
			require.NoError(t, err)
			require.NotNil(t, createRepo.capturedCreate)
		}

		var patch UpdateCardInput
		if rapid.Bool().Draw(t, "includeFront") {
			patch.Front = &front
		}
		if rapid.Bool().Draw(t, "includeBack") {
			patch.Back = &back
		}
		existing := &domain.Card{
			ID: testCardID, CardgroupID: testCardgroupID,
			CardFace: domain.CardFace{Front: "old front", Back: "old back"},
		}
		updateRepo := &mockCardRepository{findResult: existing, updateResult: existing}
		updateUC := NewCardUsecase(updateRepo, &mockCardgroupRepoForCard{
			findResult: &domain.Cardgroup{ID: testCardgroupID, OwnerID: "u1"},
		}, newTestLogger())

		field := invalidField(patch.Front, patch.Back)
		outcome, err := updateUC.Update(ctx, testCardID, patch)
		require.NoError(t, err)
		if field != "" {
			require.NotNil(t, outcome.Validation)
			require.Equal(t, field, outcome.Validation.Field)
			require.Nil(t, outcome.Card)
			require.Zero(t, updateRepo.updateCalls)
			require.Nil(t, updateRepo.capturedPatch.Front)
			require.Nil(t, updateRepo.capturedPatch.Back)
		} else {
			require.Nil(t, outcome.Validation)
		}
	})
}

func TestCardUsecase_Create_DuplicateLookupCancelled(t *testing.T) {
	t.Parallel()
	const wantCardgroupID = testCardgroupID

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
				findResult: &domain.Cardgroup{ID: domain.CardgroupID(testCardgroupID), OwnerID: "u1"},
			}
			uc := NewCardUsecase(cardRepo, cgRepo, newTestLogger())

			_, err := uc.ListCardsByCardgroupConnection(authedCtx("u1"), CardConnectionInput{
				CardgroupID: testCardgroupID,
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
				require.Equal(t, testCardgroupID, id)
				require.Equal(t, strPtr("apple"), search)
				require.Equal(t, t.Context(), ctx)
				return 0, cause
			}}
			uc := NewCardUsecase(repo, &mockCardgroupRepoForCard{findResult: &domain.Cardgroup{ID: testCardgroupID, OwnerID: "u1"}}, newTestLogger())
			out, err := uc.ListCardsByCardgroupConnection(authedCtx("u1"), CardConnectionInput{CardgroupID: testCardgroupID, Search: strPtr(" apple ")})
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

func TestCard_Create_MalformedCardgroupID_CardgroupNotFound(t *testing.T) {
	t.Parallel()
	forEachMalformedID(t, func(t *testing.T, id string) {
		cards, groups := &mockCardRepository{}, &mockOwnershipFinder{}
		uc := NewCardUsecase(cards, groups, newTestLogger())
		_, err := uc.Create(authedCtx("caller"), CreateCardInput{CardgroupID: id, Front: "front", Back: "back"})
		assertValidationError(t, err, "cardgroupId", "cardgroup not found")
		require.Zero(t, *cards)
		require.Empty(t, groups.ids)
	})
}

func TestCard_List_MalformedCardgroupID_CardgroupNotFound(t *testing.T) {
	t.Parallel()
	forEachMalformedID(t, func(t *testing.T, id string) {
		cards, groups := &mockCardRepository{}, &mockOwnershipFinder{}
		uc := NewCardUsecase(cards, groups, newTestLogger())
		_, err := uc.ListCardsByCardgroupConnection(authedCtx("caller"), CardConnectionInput{CardgroupID: id})
		assertValidationError(t, err, "cardgroupId", "cardgroup not found")
		require.Zero(t, *cards)
		require.Empty(t, groups.ids)
	})
}

func TestCard_Update_MalformedID_NotFound(t *testing.T) {
	t.Parallel()
	forEachMalformedID(t, func(t *testing.T, id string) {
		cards, groups := &mockCardRepository{}, &mockOwnershipFinder{}
		uc := NewCardUsecase(cards, groups, newTestLogger())
		out, err := uc.Update(authedCtx("caller"), id, UpdateCardInput{Front: ptr("changed")})
		require.NoError(t, err)
		require.Equal(t, UpdateCardOutcome{Validation: NewInputValidationInfo("id", "card not found")}, out)
		require.Zero(t, *cards)
		require.Empty(t, groups.ids)
	})
}

func TestCard_Delete_MalformedID_NotFound(t *testing.T) {
	t.Parallel()
	forEachMalformedID(t, func(t *testing.T, id string) {
		cards, groups := &mockCardRepository{}, &mockOwnershipFinder{}
		uc := NewCardUsecase(cards, groups, newTestLogger())
		err := uc.Delete(authedCtx("caller"), id)
		assertValidationError(t, err, "id", "card not found")
		require.Zero(t, *cards)
		require.Empty(t, groups.ids)
	})
}

func TestCard_Update_UpperCaseID_ReachesRepositoryLowerCased(t *testing.T) {
	t.Parallel()
	card := &domain.Card{ID: testCardID, CardgroupID: testCardgroupID, CardFace: domain.CardFace{Front: "front", Back: "back"}}
	cards := &mockCardRepository{findResult: card, updateResult: card}
	groups := &mockOwnershipFinder{result: &domain.Cardgroup{ID: testCardgroupID, OwnerID: "caller"}}
	uc := NewCardUsecase(cards, groups, newTestLogger())
	out, err := uc.Update(authedCtx("caller"), strings.ToUpper(testCardID), UpdateCardInput{Front: ptr("changed")})
	require.NoError(t, err)
	require.Nil(t, out.Validation)
	require.Equal(t, domain.CardID(testCardID), cards.foundID)
	require.Equal(t, domain.CardID(testCardID), cards.updatedID)
}
