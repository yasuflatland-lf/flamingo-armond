package repository_test

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"backend/internal/database"
	"backend/internal/domain"
	"backend/internal/repository"
)

type cardReadbackRow struct {
	ID          string
	CardgroupID domain.CardgroupID
	Front       domain.CardText
	Back        domain.CardText
	Position    int
}

func listCardsByCardgroup(t *testing.T, ctx context.Context, cardgroupID string) []*cardReadbackRow {
	t.Helper()
	var rows []*cardReadbackRow
	require.NoError(t, testDB.GORM.WithContext(ctx).Table("cards").
		Where("cardgroup_id = ?", cardgroupID).
		Order("created_at ASC, id ASC").Find(&rows).Error)
	return rows
}

func newCard(cardgroupID domain.CardgroupID, front, back string) *domain.Card {
	now := time.Now().UTC().Truncate(time.Microsecond)
	return &domain.Card{
		ID:          uuid.NewString(),
		CardgroupID: cardgroupID,
		CardFace: domain.CardFace{
			Front: domain.CardText(front),
			Back:  domain.CardText(back),
		},
		CreatedAt: now,
		UpdatedAt: now,
	}
}

func insertCardgroup(t *testing.T, ctx context.Context, ownerID string) *domain.Cardgroup {
	t.Helper()
	cg := newCardgroup(ownerID, "Cards Repo Group")
	seedCardgroup(t, ctx, cg)
	return cg
}

func TestCardRepository_CRUD(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ownerID := insertAuthUser(t, ctx)
	cg := insertCardgroup(t, ctx, ownerID)
	repo := repository.NewCardRepository(testDB.GORM)

	card := newCard(cg.ID, "front", "back")
	card.UpdatedAt = time.Unix(1, 0).UTC()
	require.NoError(t, repo.Create(ctx, card))

	got, err := repo.FindByID(ctx, card.ID)
	require.NoError(t, err)
	require.Equal(t, card.ID, got.ID)
	require.Equal(t, cg.ID, got.CardgroupID)
	require.Equal(t, domain.CardText("front"), got.Front)
	require.Equal(t, domain.CardText("back"), got.Back)
	require.Equal(t, card.UpdatedAt, got.UpdatedAt,
		"Create must copy the database-assigned updated_at back into the aggregate")
	require.NotEqual(t, time.Unix(1, 0).UTC(), card.UpdatedAt)

	time.Sleep(5 * time.Millisecond)
	front := "updated front"
	updated, err := repo.Update(ctx, card.ID, repository.CardUpdate{Front: &front})
	require.NoError(t, err)
	require.Equal(t, domain.CardText(front), updated.Front)
	require.Equal(t, domain.CardText("back"), updated.Back)
	require.True(t, updated.UpdatedAt.After(got.UpdatedAt))

	require.NoError(t, repo.Delete(ctx, card.ID))
	_, err = repo.FindByID(ctx, card.ID)
	require.True(t, errors.Is(err, repository.ErrNotFound), "got %v", err)
}

func TestCardRepository_FindByIDs(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ownerID := insertAuthUser(t, ctx)
	cg := insertCardgroup(t, ctx, ownerID)
	repo := repository.NewCardRepository(testDB.GORM)

	card1 := newCard(cg.ID, "front 1", "back 1")
	card2 := newCard(cg.ID, "front 2", "back 2")
	require.NoError(t, repo.Create(ctx, card1))
	require.NoError(t, repo.Create(ctx, card2))

	missing := uuid.NewString()
	got, err := repo.FindByIDs(ctx, []string{card1.ID, missing, card2.ID})
	require.NoError(t, err)
	require.Len(t, got, 2)
	require.NotNil(t, got[card1.ID])
	require.Nil(t, got[missing])
	require.NotNil(t, got[card2.ID])

	empty, err := repo.FindByIDs(ctx, nil)
	require.NoError(t, err)
	require.Empty(t, empty)
}

func TestCardRepository_LockSwipeTargetTx_LocksCardOnly(t *testing.T) {
	ctx := context.Background()
	ownerID := insertAuthUser(t, ctx)
	cg := insertCardgroup(t, ctx, ownerID)
	repo := repository.NewCardRepository(testDB.GORM)
	card := newCard(cg.ID, "front", "back")
	require.NoError(t, repo.Create(ctx, card))

	tx1 := testDB.GORM.WithContext(ctx).Begin()
	require.NoError(t, tx1.Error)
	defer tx1.Rollback()
	target, err := repo.LockSwipeTargetTx(ctx, repository.NewTxForTest(tx1), strings.ToUpper(card.ID), cg.ID, domain.UserID(ownerID))
	require.NoError(t, err)

	tx2 := testDB.GORM.WithContext(ctx).Begin()
	require.NoError(t, tx2.Error)
	defer tx2.Rollback()
	require.Equal(t, repository.SwipeTarget{CardID: card.ID, CardgroupID: cg.ID}, target)
	var id string
	require.NoError(t, tx2.Raw("SELECT id FROM cardgroups WHERE id = ? FOR UPDATE NOWAIT", cg.ID).Row().Scan(&id))
	err = tx2.Raw("SELECT id FROM cards WHERE id = ? FOR UPDATE NOWAIT", card.ID).Row().Scan(&id)
	var pgErr *pgconn.PgError
	require.ErrorAs(t, err, &pgErr)
	require.Equal(t, "55P03", pgErr.Code)
}

func TestCardRepository_LockSwipeTargetTx_RejectsMismatch(t *testing.T) {
	ctx := context.Background()
	owner := insertAuthUser(t, ctx)
	cg := insertCardgroup(t, ctx, owner)
	repo := repository.NewCardRepository(testDB.GORM)
	card := newCard(cg.ID, "front", "back")
	require.NoError(t, repo.Create(ctx, card))
	for _, tc := range []struct {
		name, id string
		group    domain.CardgroupID
		user     string
	}{
		{"other group", card.ID, insertCardgroup(t, ctx, owner).ID, owner},
		{"other owner", card.ID, cg.ID, insertAuthUser(t, ctx)},
		{"missing", uuid.NewString(), cg.ID, owner},
		{"invalid card", "invalid", cg.ID, owner},
		{"invalid group", card.ID, "invalid", owner},
		{"invalid owner", card.ID, cg.ID, "invalid"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tx := testDB.GORM.Begin()
			require.NoError(t, tx.Error)
			defer tx.Rollback()
			_, err := repo.LockSwipeTargetTx(ctx, repository.NewTxForTest(tx), tc.id, tc.group, domain.UserID(tc.user))
			require.ErrorIs(t, err, repository.ErrNotFound)
			var id string
			require.NoError(t, testDB.GORM.Raw("SELECT id FROM cards WHERE id = ? FOR UPDATE NOWAIT", card.ID).Row().Scan(&id))
		})
	}
}

func TestCardRepository_FindDueCards_ScheduleMatchesFSRSRepository(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ownerID := insertAuthUser(t, ctx)
	cg := insertCardgroup(t, ctx, ownerID)
	repo := repository.NewCardRepository(testDB.GORM)
	card := newCard(cg.ID, "scheduled", "back")
	require.NoError(t, repo.Create(ctx, card))
	now := time.Now().UTC()
	ucs := domain.NewUserCardFSRSForNewCard(domain.UserID(ownerID), card.ID, now.Add(-72*time.Hour))
	ucs.State = domain.FSRSState{
		Phase: domain.FSRSPhaseReview, Due: now.Add(-time.Hour), LastReview: now.Add(-49 * time.Hour),
		Stability: 3.5, Difficulty: 6.25, Reps: 7, Lapses: 1, ScheduledDays: 2,
	}
	require.NoError(t, testDB.GORM.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return upsertUserCardFSRSTx(ctx, tx, ucs)
	}))
	want, err := repository.NewUserCardFSRSRepository(testDB.GORM).FindByUserAndCardIDs(ctx, ownerID, []string{card.ID})
	require.NoError(t, err)
	require.NotNil(t, want[card.ID])
	candidates, err := repo.FindDueCardsForUser(ctx, domain.UserID(ownerID), cg.ID, domain.NewLearnWindow(now), 10)
	require.NoError(t, err)
	got := strongestThenNew(candidates)
	require.Len(t, got, 1)
	require.Equal(t, want[card.ID], got[0].Schedule)
}

func TestCardRepository_FindDueCards_InvalidState(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ownerID := insertAuthUser(t, ctx)
	cg := insertCardgroup(t, ctx, ownerID)
	repo := repository.NewCardRepository(testDB.GORM)
	now := time.Now().UTC().Truncate(time.Microsecond)

	card := newCard(cg.ID, "invalid-state", "back")
	require.NoError(t, repo.Create(ctx, card))

	sqlDB, err := testDB.GORM.DB()
	require.NoError(t, err)
	_, err = sqlDB.ExecContext(ctx,
		`INSERT INTO user_card_fsrs
			 (user_id, card_id, state, due, stability, difficulty, reps, lapses, last_review, scheduled_days, created_at, updated_at)
			 VALUES ($1, $2, $3, $4, 0, 5.0, 0, 0, $5, 0, now(), now())`,
		ownerID, card.ID, 99, now.Add(-time.Minute), now.Add(-25*time.Hour),
	)
	require.NoError(t, err)

	_, err = repo.FindDueCardsForUser(ctx, domain.UserID(ownerID), cg.ID, domain.LearnWindow{
		Now:            now,
		ReviewedBefore: now.Add(time.Second),
		DueBefore:      domain.EndOfLearnDay(now),
	}, 10)
	require.ErrorContains(t, err, "invalid FSRSPhase value 99")
}

func TestCardRepo_Create_DuplicateFront(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ownerID := insertAuthUser(t, ctx)
	cg := insertCardgroup(t, ctx, ownerID)
	repo := repository.NewCardRepository(testDB.GORM)

	first := newCard(cg.ID, "same-front", "back-one")
	if err := repo.Create(ctx, first); err != nil {
		t.Fatalf("Create (first): %v", err)
	}

	second := newCard(cg.ID, "same-front", "back-two")
	err := repo.Create(ctx, second)
	if !errors.Is(err, repository.ErrCardDuplicateFront) {
		t.Fatalf("Create (duplicate): want ErrCardDuplicateFront, got %v", err)
	}
	if errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("ErrCardDuplicateFront must not match ErrNotFound, got %v", err)
	}
}

func TestCardRepo_Update_DuplicateFront(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ownerID := insertAuthUser(t, ctx)
	cg := insertCardgroup(t, ctx, ownerID)
	repo := repository.NewCardRepository(testDB.GORM)

	first := newCard(cg.ID, "taken-front", "back-one")
	require.NoError(t, repo.Create(ctx, first))
	second := newCard(cg.ID, "other-front", "back-two")
	require.NoError(t, repo.Create(ctx, second))

	taken := "taken-front"
	_, err := repo.Update(ctx, second.ID, repository.CardUpdate{Front: &taken})
	require.ErrorIs(t, err, repository.ErrCardDuplicateFront,
		"Update onto an existing (cardgroup_id, front) must return ErrCardDuplicateFront")
	require.False(t, errors.Is(err, repository.ErrNotFound),
		"ErrCardDuplicateFront must not match ErrNotFound, got %v", err)
}

func strongestThenNew(c domain.LearnQueueCandidates) []domain.DueCard {
	return append(c.StrongestReviews, c.NewCards...)
}

func repoCardIDs(cards []domain.DueCard) []string {
	out := make([]string, len(cards))
	for i, dc := range cards {
		out[i] = dc.Card.ID
	}
	return out
}

func upsertDueCardState(
	t *testing.T,
	ctx context.Context,
	ownerID string,
	card *domain.Card,
	now, due, lastReview time.Time,
	stability float64,
) {
	t.Helper()
	require.NoError(t, testDB.GORM.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		state := domain.NewUserCardFSRSForNewCard(domain.UserID(ownerID), card.ID, now)
		state.State.Phase = domain.FSRSPhaseReview
		state.State.Due = due
		state.State.LastReview = lastReview
		state.State.Stability = stability
		state.State.Reps = 1
		return upsertUserCardFSRSTx(ctx, tx, state)
	}))
}

func TestCardRepo_FindByCardgroupAndFront(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ownerID := insertAuthUser(t, ctx)
	cg := insertCardgroup(t, ctx, ownerID)
	repo := repository.NewCardRepository(testDB.GORM)

	card := newCard(cg.ID, "find-front", "find-back")
	if err := repo.Create(ctx, card); err != nil {
		t.Fatalf("Create: %v", err)
	}

	got, err := repo.FindByCardgroupAndFront(ctx, string(cg.ID), "find-front")
	if err != nil {
		t.Fatalf("FindByCardgroupAndFront (hit): %v", err)
	}
	if got.ID != card.ID {
		t.Errorf("FindByCardgroupAndFront (hit): ID = %q, want %q", got.ID, card.ID)
	}
	if got.Back != "find-back" {
		t.Errorf("FindByCardgroupAndFront (hit): Back = %q, want %q", string(got.Back), "find-back")
	}

	_, err = repo.FindByCardgroupAndFront(ctx, string(cg.ID), "no-such-front")
	if !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("FindByCardgroupAndFront (miss): want ErrNotFound, got %v", err)
	}
}

func TestCardRepository_OnCardgroupDeleteCascade(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ownerID := insertAuthUser(t, ctx)
	cg := insertCardgroup(t, ctx, ownerID)
	cardRepo := repository.NewCardRepository(testDB.GORM)
	cgRepo := repository.NewCardgroupRepository(testDB.GORM)

	card := newCard(cg.ID, "front", "back")
	require.NoError(t, cardRepo.Create(ctx, card))
	require.NoError(t, cgRepo.Delete(ctx, string(cg.ID)))

	_, err := cardRepo.FindByID(ctx, card.ID)
	require.True(t, errors.Is(err, repository.ErrNotFound), "got %v", err)
}

func TestCardRepo_FindByCardgroupAndFront_CardgroupScoped(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ownerID := insertAuthUser(t, ctx)
	repo := repository.NewCardRepository(testDB.GORM)

	cgA := insertCardgroup(t, ctx, ownerID)
	cgB := insertCardgroup(t, ctx, ownerID)

	cardA := newCard(cgA.ID, "apple", "back-A")
	cardB := newCard(cgB.ID, "apple", "back-B")
	require.NoError(t, repo.Create(ctx, cardA))
	require.NoError(t, repo.Create(ctx, cardB))

	got, err := repo.FindByCardgroupAndFront(ctx, string(cgB.ID), "apple")
	require.NoError(t, err)
	require.Equal(t, cardB.ID, got.ID, "must return cardgroup B's card, not cardgroup A's")
}

func TestCardRepo_FindByCardgroupAndFront_TrimSensitive(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ownerID := insertAuthUser(t, ctx)
	cg := insertCardgroup(t, ctx, ownerID)
	repo := repository.NewCardRepository(testDB.GORM)

	card := newCard(cg.ID, "apple", "back")
	require.NoError(t, repo.Create(ctx, card))

	_, err := repo.FindByCardgroupAndFront(ctx, string(cg.ID), " apple ")
	require.True(t, errors.Is(err, repository.ErrNotFound),
		"padded front must not match exact-stored value; got %v", err)
}

func TestCardRepo_Create_OtherUniqueViolationNotMisclassified(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ownerID := insertAuthUser(t, ctx)
	cgA := insertCardgroup(t, ctx, ownerID)
	cgB := insertCardgroup(t, ctx, ownerID)
	repo := repository.NewCardRepository(testDB.GORM)

	fixedID := uuid.NewString()
	first := newCard(cgA.ID, "front-pkey-1", "back-1")
	first.ID = fixedID
	require.NoError(t, repo.Create(ctx, first))

	second := newCard(cgB.ID, "front-pkey-2", "back-2")
	second.ID = fixedID
	err := repo.Create(ctx, second)

	require.Error(t, err, "duplicate primary key must return an error")
	require.False(t, errors.Is(err, repository.ErrCardDuplicateFront),
		"cards_pkey violation must not be classified as ErrCardDuplicateFront; got %v", err)

	var pgErr *pgconn.PgError
	require.True(t, errors.As(err, &pgErr), "underlying error must be a pgconn.PgError; got %T %v", err, err)
	require.Equal(t, "23505", pgErr.Code)
}

func strPtr(s string) *string { return &s }

func TestCardRepo_FindPageByCardgroup_Search(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ownerID := insertAuthUser(t, ctx)
	cg := insertCardgroup(t, ctx, ownerID)
	repo := repository.NewCardRepository(testDB.GORM)

	cardApple := newCard(cg.ID, "apple pie", "a sweet dessert")
	cardBanana := newCard(cg.ID, "banana split", "COLD dessert with fruit")
	cardCherry := newCard(cg.ID, "100% cherry", "tart fruit")
	cardUnderscore := newCard(cg.ID, "a_b_c pattern", "matches underscore")
	cardBackslash := newCard(cg.ID, `back\slash`, "literal backslash front")
	require.NoError(t, repo.Create(ctx, cardApple))
	require.NoError(t, repo.Create(ctx, cardBanana))
	require.NoError(t, repo.Create(ctx, cardCherry))
	require.NoError(t, repo.Create(ctx, cardUnderscore))
	require.NoError(t, repo.Create(ctx, cardBackslash))

	ids := func(cards []*domain.Card) []string {
		out := make([]string, len(cards))
		for i, c := range cards {
			out[i] = c.ID
		}
		return out
	}
	contains := func(cards []*domain.Card, id string) bool {
		for _, c := range cards {
			if c.ID == id {
				return true
			}
		}
		return false
	}

	t.Run("hit on front substring", func(t *testing.T) {
		t.Parallel()
		got, err := repo.FindPageByCardgroup(
			ctx, string(cg.ID), nil, 10, strPtr("apple"),
		)
		require.NoError(t, err)
		total, err := repo.CountByCardgroup(ctx, string(cg.ID), strPtr("apple"))
		require.NoError(t, err)
		require.Equal(t, int64(1), total, "totalCount must reflect search filter")
		require.Len(t, got, 1)
		require.Equal(t, cardApple.ID, got[0].ID)
		_ = ids(got)
	})

	t.Run("hit on back substring", func(t *testing.T) {
		t.Parallel()
		got, err := repo.FindPageByCardgroup(
			ctx, string(cg.ID), nil, 10, strPtr("dessert"),
		)
		require.NoError(t, err)
		total, err := repo.CountByCardgroup(ctx, string(cg.ID), strPtr("dessert"))
		require.NoError(t, err)
		require.Equal(t, int64(2), total)
		require.Len(t, got, 2)
		require.True(t, contains(got, cardApple.ID))
		require.True(t, contains(got, cardBanana.ID))
	})

	t.Run("miss: no match", func(t *testing.T) {
		t.Parallel()
		got, err := repo.FindPageByCardgroup(
			ctx, string(cg.ID), nil, 10, strPtr("zzznomatch"),
		)
		require.NoError(t, err)
		total, err := repo.CountByCardgroup(ctx, string(cg.ID), strPtr("zzznomatch"))
		require.NoError(t, err)
		require.Equal(t, int64(0), total)
		require.Empty(t, got)
	})

	t.Run("nil search returns all cards", func(t *testing.T) {
		t.Parallel()
		got, err := repo.FindPageByCardgroup(
			ctx, string(cg.ID), nil, 10, nil,
		)
		require.NoError(t, err)
		total, err := repo.CountByCardgroup(ctx, string(cg.ID), nil)
		require.NoError(t, err)
		require.Equal(t, int64(5), total)
		require.Len(t, got, 5)
	})

	t.Run("empty string search returns all cards (defensive)", func(t *testing.T) {
		t.Parallel()
		got, err := repo.FindPageByCardgroup(
			ctx, string(cg.ID), nil, 10, strPtr(""),
		)
		require.NoError(t, err)
		total, err := repo.CountByCardgroup(ctx, string(cg.ID), strPtr(""))
		require.NoError(t, err)
		require.Equal(t, int64(5), total)
		require.Len(t, got, 5)
	})

	t.Run("percent metachar treated literally", func(t *testing.T) {
		t.Parallel()
		got, err := repo.FindPageByCardgroup(
			ctx, string(cg.ID), nil, 10, strPtr("100%"),
		)
		require.NoError(t, err)
		total, err := repo.CountByCardgroup(ctx, string(cg.ID), strPtr("100%"))
		require.NoError(t, err)
		require.Equal(t, int64(1), total)
		require.Len(t, got, 1)
		require.Equal(t, cardCherry.ID, got[0].ID)
	})

	t.Run("underscore metachar treated literally", func(t *testing.T) {
		t.Parallel()
		got, err := repo.FindPageByCardgroup(
			ctx, string(cg.ID), nil, 10, strPtr("a_b"),
		)
		require.NoError(t, err)
		total, err := repo.CountByCardgroup(ctx, string(cg.ID), strPtr("a_b"))
		require.NoError(t, err)
		require.Equal(t, int64(1), total)
		require.Len(t, got, 1)
		require.Equal(t, cardUnderscore.ID, got[0].ID)
	})

	t.Run("backslash metachar treated literally", func(t *testing.T) {
		t.Parallel()
		got, err := repo.FindPageByCardgroup(
			ctx, string(cg.ID), nil, 10, strPtr(`back\slash`),
		)
		require.NoError(t, err)
		total, err := repo.CountByCardgroup(ctx, string(cg.ID), strPtr(`back\slash`))
		require.NoError(t, err)
		require.Equal(t, int64(1), total)
		require.Len(t, got, 1)
		require.Equal(t, cardBackslash.ID, got[0].ID)
	})

	t.Run("case insensitive", func(t *testing.T) {
		t.Parallel()
		got, err := repo.FindPageByCardgroup(
			ctx, string(cg.ID), nil, 10, strPtr("cold"),
		)
		require.NoError(t, err)
		total, err := repo.CountByCardgroup(ctx, string(cg.ID), strPtr("cold"))
		require.NoError(t, err)
		require.Equal(t, int64(1), total)
		require.Len(t, got, 1)
		require.Equal(t, cardBanana.ID, got[0].ID)
	})
}

func TestCardRepo_FindPageByCardgroup_Search_CrossTenantNonLeak(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ownerID := insertAuthUser(t, ctx)
	repo := repository.NewCardRepository(testDB.GORM)

	cgA := insertCardgroup(t, ctx, ownerID)
	cgB := insertCardgroup(t, ctx, ownerID)

	cardA := newCard(cgA.ID, "shared front", "back-A")
	cardB := newCard(cgB.ID, "shared front", "back-B")
	require.NoError(t, repo.Create(ctx, cardA))
	require.NoError(t, repo.Create(ctx, cardB))

	got, err := repo.FindPageByCardgroup(
		ctx, string(cgB.ID), nil, 10, strPtr("shared"),
	)
	require.NoError(t, err)
	total, err := repo.CountByCardgroup(ctx, string(cgB.ID), strPtr("shared"))
	require.NoError(t, err)
	require.Equal(t, int64(1), total, "only cardgroup B's card should match")
	require.Len(t, got, 1)
	require.Equal(t, cardB.ID, got[0].ID, "must return cardgroup B's card, not cardgroup A's")
}

func TestCardRepository_FindDueCards_ReviewWindowUsesLearnDayEnd(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ownerID := insertAuthUser(t, ctx)
	cg := insertCardgroup(t, ctx, ownerID)
	repo := repository.NewCardRepository(testDB.GORM)
	now := time.Date(2026, 7, 18, 23, 0, 0, 0, time.UTC)
	start := domain.StartOfLearnDay(now)
	end := domain.EndOfLearnDay(now)
	lateDue := time.Date(2026, 7, 18, 23, 30, 0, 0, time.UTC)

	dueLaterToday := newCard(cg.ID, "review-due-late", "back")
	atBoundary := newCard(cg.ID, "review-due-at-day-end", "back")
	afterBoundary := newCard(cg.ID, "review-due-after-day-end", "back")
	for _, card := range []*domain.Card{dueLaterToday, atBoundary, afterBoundary} {
		require.NoError(t, repo.Create(ctx, card))
	}
	lastReview := now.Add(-25 * time.Hour)
	upsertDueCardState(t, ctx, ownerID, dueLaterToday, now, lateDue, lastReview, 20)
	upsertDueCardState(t, ctx, ownerID, atBoundary, now, end, lastReview, 20)
	upsertDueCardState(t, ctx, ownerID, afterBoundary, now, end.Add(time.Second), lastReview, 20)

	candidates, err := repo.FindDueCardsForUser(ctx, domain.UserID(ownerID), cg.ID, domain.LearnWindow{
		Now:            now,
		ReviewedBefore: start,
		DueBefore:      end,
	}, 10)
	require.NoError(t, err)
	got := strongestThenNew(candidates)
	require.Equal(t, []string{dueLaterToday.ID}, repoCardIDs(got),
		"reviews due later today are included; reviews due exactly at day end are excluded")
}

func TestCardRepository_FindDueCards_ReviewWindowExcludesSameLearnDayReviews(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ownerID := insertAuthUser(t, ctx)
	cg := insertCardgroup(t, ctx, ownerID)
	repo := repository.NewCardRepository(testDB.GORM)
	now := time.Date(2026, 7, 18, 23, 0, 0, 0, time.UTC)
	start := domain.StartOfLearnDay(now)
	end := domain.EndOfLearnDay(now)
	due := now.Add(-time.Hour)

	sameUTCDate := newCard(cg.ID, "same-utc-date", "back")
	atBound := newCard(cg.ID, "at-day-start", "back")
	oneSecondBefore := newCard(cg.ID, "one-second-before-bound", "back")
	fullDayElapsed := newCard(cg.ID, "reviewed-25h-ago", "back")
	for _, card := range []*domain.Card{sameUTCDate, atBound, oneSecondBefore, fullDayElapsed} {
		require.NoError(t, repo.Create(ctx, card))
	}
	oneSecondBeforeLastReview := start.Add(-time.Second)
	upsertDueCardState(t, ctx, ownerID, sameUTCDate, now, due,
		time.Date(2026, 7, 18, 9, 0, 0, 0, time.UTC), 20)
	upsertDueCardState(t, ctx, ownerID, atBound, now, due, start, 20)
	upsertDueCardState(t, ctx, ownerID, oneSecondBefore, now, due,
		oneSecondBeforeLastReview, 20)
	upsertDueCardState(t, ctx, ownerID, fullDayElapsed, now, due, now.Add(-25*time.Hour), 20)

	candidates, err := repo.FindDueCardsForUser(ctx, domain.UserID(ownerID), cg.ID, domain.LearnWindow{
		Now:            now,
		ReviewedBefore: start,
		DueBefore:      end,
	}, 10)
	require.NoError(t, err)
	got := strongestThenNew(candidates)
	require.ElementsMatch(t,
		[]string{oneSecondBefore.ID, fullDayElapsed.ID}, repoCardIDs(got),
		"a review card is served early exactly when its last review fell on an earlier UTC calendar date")
	require.NotContains(t, repoCardIDs(got), sameUTCDate.ID,
		"a repeat on the same UTC date earns zero stability growth and must not take a review slot")
	require.NotContains(t, repoCardIDs(got), atBound.ID,
		"the day start is exclusive")
	require.Less(t, now.Sub(oneSecondBeforeLastReview), 24*time.Hour)

	seen := map[string]bool{}
	for _, dueCard := range got {
		require.False(t, seen[dueCard.Card.ID], "the two windows must not return a card twice")
		seen[dueCard.Card.ID] = true
	}
}

func TestCardRepository_FindDueCards_NewWindowKeepsImportedRowOrderInsideBatch(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	ownerID := insertAuthUser(t, ctx)
	cg := insertCardgroup(t, ctx, ownerID)
	repo := repository.NewCardRepository(testDB.GORM)
	now := time.Now().UTC().Truncate(time.Microsecond)

	ids := []string{uuid.NewString(), uuid.NewString(), uuid.NewString()}
	sort.Strings(ids)
	for i := len(ids) - 1; i >= 0; i-- {
		c := newCard(cg.ID, fmt.Sprintf("imported-%d", i), "back")
		c.ID = ids[i]
		c.CreatedAt = now.Add(-time.Hour)
		c.Position = 0
		require.NoError(t, repo.Create(ctx, c))
	}

	candidates, err := repo.FindDueCardsForUser(ctx, domain.UserID(ownerID), cg.ID, domain.NewLearnWindow(now), 3)
	require.NoError(t, err)
	require.Equal(t, ids, repoCardIDs(candidates.NewCards))
}

func TestCardRepository_FindPracticeCards_ComplementsReviewWindowAtLearnDayStart(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ownerID := insertAuthUser(t, ctx)
	cg := insertCardgroup(t, ctx, ownerID)
	repo := repository.NewCardRepository(testDB.GORM)
	now := time.Date(2026, 7, 18, 23, 0, 0, 0, time.UTC)
	w := domain.NewLearnWindow(now)
	due := now.Add(-time.Hour)

	sameDay := newCard(cg.ID, "reviewed-same-day", "back")
	atDayStart := newCard(cg.ID, "reviewed-at-day-start", "back")
	beforeDayStart := newCard(cg.ID, "reviewed-before-day-start", "back")
	for _, card := range []*domain.Card{sameDay, atDayStart, beforeDayStart} {
		require.NoError(t, repo.Create(ctx, card))
	}
	upsertDueCardState(t, ctx, ownerID, sameDay, now, due,
		time.Date(2026, 7, 18, 11, 0, 0, 0, time.UTC), 20)
	upsertDueCardState(t, ctx, ownerID, atDayStart, now, due,
		w.ReviewedBefore, 20)
	upsertDueCardState(t, ctx, ownerID, beforeDayStart, now, due,
		time.Date(2026, 7, 17, 23, 0, 0, 0, time.UTC), 20)

	candidates, err := repo.FindDueCardsForUser(ctx, domain.UserID(ownerID), cg.ID, w, 10)
	require.NoError(t, err)
	learn := strongestThenNew(candidates)
	require.Equal(t, []string{beforeDayStart.ID}, repoCardIDs(learn),
		"only the card reviewed before the UTC date start is review-eligible")

	practice, err := repo.FindPracticeCardsForUser(ctx, domain.UserID(ownerID), cg.ID, w.PracticeReviewedAfter(), 10)
	require.NoError(t, err)
	require.ElementsMatch(t, []string{sameDay.ID, atDayStart.ID}, repoCardIDs(practice),
		"practice holds every reviewed card the review window withholds by last_review")

	union := map[string]bool{}
	for _, id := range repoCardIDs(learn) {
		union[id] = true
	}
	for _, id := range repoCardIDs(practice) {
		require.False(t, union[id], "a card must not appear in both windows")
		union[id] = true
	}
	require.Len(t, union, 3, "together the two windows cover every due reviewed card")
}

func TestCardRepo_CountMatchingFrontsFold_DistinctCaseVariants(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ownerID := insertAuthUser(t, ctx)
	cg := insertCardgroup(t, ctx, ownerID)
	repo := repository.NewCardRepository(testDB.GORM)

	apple := newCard(cg.ID, "Apple", "a")
	appleLower := newCard(cg.ID, "apple", "a2")
	banana := newCard(cg.ID, "banana", "b")
	require.NoError(t, repo.Create(ctx, apple))
	require.NoError(t, repo.Create(ctx, appleLower))
	require.NoError(t, repo.Create(ctx, banana))

	n, err := repo.CountMatchingFrontsFold(ctx, string(cg.ID), []string{"apple", "banana", "cherry"})
	require.NoError(t, err)
	require.Equal(t, int64(2), n, "Apple/apple count once and banana counts once")

	n0, err := repo.CountMatchingFrontsFold(ctx, string(cg.ID), []string{})
	require.NoError(t, err)
	require.Equal(t, int64(0), n0)
}

func TestCardRepo_CountMatchingFrontsFold_SpansChunks(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ownerID := insertAuthUser(t, ctx)
	cg := insertCardgroup(t, ctx, ownerID)
	repo := repository.NewCardRepository(testDB.GORM)

	// A single statement would exceed pgx's 65,535-parameter limit.
	// Repeating a front across chunks exposes double counting.
	const count = 15001
	const pad = 55000
	cards := make([]*domain.Card, count)
	fronts := make([]string, 0, pad+count+1)
	for i := range pad {
		fronts = append(fronts, fmt.Sprintf("absent-%05d", i))
	}
	for i := range cards {
		cards[i] = newCard(cg.ID, fmt.Sprintf("Front-%05d", i), "back")
		fronts = append(fronts, fmt.Sprintf("front-%05d", i))
	}
	fronts = append(fronts, "front-00000")
	require.NoError(t, testDB.GORM.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		_, txErr := repo.UpsertManyTx(ctx, repository.NewTxForTest(tx), cards)
		return txErr
	}))

	n, err := repo.CountMatchingFrontsFold(ctx, string(cg.ID), fronts)
	require.NoError(t, err)
	require.Equal(t, int64(count), n)
}

func TestCardRepository_FindDueCards_HighStabilityReviewIsServed(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ownerID := insertAuthUser(t, ctx)
	cg := insertCardgroup(t, ctx, ownerID)
	repo := repository.NewCardRepository(testDB.GORM)
	now := time.Date(2026, 9, 13, 3, 0, 0, 0, time.UTC)
	card := newCard(cg.ID, "high-stability", "back")
	require.NoError(t, repo.Create(ctx, card))
	upsertDueCardState(t, ctx, ownerID, card, now, now.Add(-24*time.Hour), now.Add(-2*24*time.Hour), 20)
	for i := 0; i < 25; i++ {
		low := newCard(cg.ID, fmt.Sprintf("low-stability-%d", i), "back")
		require.NoError(t, repo.Create(ctx, low))
		upsertDueCardState(t, ctx, ownerID, low, now, now.Add(-24*time.Hour), now.Add(-10*24*time.Hour), 2)
	}
	candidates, err := repo.FindDueCardsForUser(ctx, domain.UserID(ownerID), cg.ID, domain.NewLearnWindow(now), 20)
	require.NoError(t, err)
	got := strongestThenNew(candidates)
	require.Len(t, got, 20)
	require.Equal(t, card.ID, got[0].Card.ID)
}

func TestCardRepository_FindDueCards_WeakestReviewsLowestRetrievabilityFirst(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	owner := insertAuthUser(t, ctx)
	group := insertCardgroup(t, ctx, owner)
	repo := repository.NewCardRepository(testDB.GORM)
	now := time.Date(2026, 9, 13, 3, 0, 0, 0, time.UTC)
	for i := range 6 {
		card := newCard(group.ID, fmt.Sprintf("review-%d", i), "back")
		require.NoError(t, repo.Create(ctx, card))
		upsertDueCardState(t, ctx, owner, card, now, now, now.Add(-time.Duration(i+1)*24*time.Hour), 2)
	}
	got, err := repo.FindDueCardsForUser(ctx, domain.UserID(owner), group.ID, domain.NewLearnWindow(now), 20)
	require.NoError(t, err)
	ids := repoCardIDs(got.StrongestReviews)
	require.Len(t, ids, 6)
	require.Equal(t, []string{ids[5], ids[4], ids[3], ids[2]}, repoCardIDs(got.WeakestReviews))
}

func TestCardRepository_FindDueCards_WeakestReviewsLimitedToForgottenShare(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	owner := insertAuthUser(t, ctx)
	group := insertCardgroup(t, ctx, owner)
	repo := repository.NewCardRepository(testDB.GORM)
	now := time.Date(2026, 9, 13, 3, 0, 0, 0, time.UTC)
	for i := range 12 {
		card := newCard(group.ID, fmt.Sprintf("review-%d", i), "back")
		require.NoError(t, repo.Create(ctx, card))
		upsertDueCardState(t, ctx, owner, card, now, now, now.Add(-time.Duration(i+1)*24*time.Hour), 2)
	}
	for limit, want := range map[int]int{4: 1, 5: 1, 10: 2} {
		got, err := repo.FindDueCardsForUser(ctx, domain.UserID(owner), group.ID, domain.NewLearnWindow(now), limit)
		require.NoError(t, err)
		require.Len(t, got.WeakestReviews, want, "limit %d", limit)
	}
}

func TestCardRepository_FindDueCards_WeakestReviewsTieBreakByDueThenID(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	owner := insertAuthUser(t, ctx)
	group := insertCardgroup(t, ctx, owner)
	repo := repository.NewCardRepository(testDB.GORM)
	now := time.Date(2026, 9, 13, 3, 0, 0, 0, time.UTC)
	var ids []string
	for i := range 3 {
		card := newCard(group.ID, fmt.Sprintf("tie-%d", i), "back")
		require.NoError(t, repo.Create(ctx, card))
		ids = append(ids, card.ID)
		due := now
		if i > 0 {
			due = now.Add(-time.Hour)
		}
		upsertDueCardState(t, ctx, owner, card, now, due, now.Add(-48*time.Hour), 2)
	}
	sort.Strings(ids[1:])
	got, err := repo.FindDueCardsForUser(ctx, domain.UserID(owner), group.ID, domain.NewLearnWindow(now), 20)
	require.NoError(t, err)
	require.Equal(t, []string{ids[1], ids[2], ids[0]}, repoCardIDs(got.WeakestReviews))
}

func TestCardRepository_FindDueCards_WeakestReviewsUseTheReviewWindow(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	owner := insertAuthUser(t, ctx)
	group := insertCardgroup(t, ctx, owner)
	repo := repository.NewCardRepository(testDB.GORM)
	now := time.Date(2026, 9, 13, 3, 0, 0, 0, time.UTC)
	fresh := newCard(group.ID, "new", "back")
	require.NoError(t, repo.Create(ctx, fresh))
	got, err := repo.FindDueCardsForUser(ctx, domain.UserID(owner), group.ID, domain.NewLearnWindow(now), 20)
	require.NoError(t, err)
	require.Empty(t, got.WeakestReviews)
	require.Equal(t, []string{fresh.ID}, repoCardIDs(got.NewCards))

	today := newCard(group.ID, "today", "back")
	tomorrow := newCard(group.ID, "tomorrow", "back")
	due := newCard(group.ID, "due", "back")
	for _, card := range []*domain.Card{today, tomorrow, due} {
		require.NoError(t, repo.Create(ctx, card))
	}
	w := domain.NewLearnWindow(now)
	yesterday := now.Add(-24 * time.Hour)
	upsertDueCardState(t, ctx, owner, today, now, now, w.ReviewedBefore, 2)
	upsertDueCardState(t, ctx, owner, tomorrow, now, w.DueBefore, yesterday, 2)
	upsertDueCardState(t, ctx, owner, due, now, now, yesterday, 2)
	got, err = repo.FindDueCardsForUser(ctx, domain.UserID(owner), group.ID, w, 20)
	require.NoError(t, err)
	require.Equal(t, []string{due.ID}, repoCardIDs(got.StrongestReviews))
	require.Equal(t, []string{due.ID}, repoCardIDs(got.WeakestReviews))
}

func TestCardRepository_FindDueCards_RunsOneStatement(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	owner := insertAuthUser(t, ctx)
	group := insertCardgroup(t, ctx, owner)
	db, err := database.Open(ctx, database.Config{URL: testDSN, MaxConns: 1})
	require.NoError(t, err)
	t.Cleanup(db.Close)
	selects := 0
	count := func(tx *gorm.DB) {
		sql := strings.ToUpper(strings.TrimSpace(tx.Statement.SQL.String()))
		if strings.HasPrefix(sql, "SELECT") || strings.HasPrefix(sql, "WITH") {
			selects++
		}
	}
	require.NoError(t, db.GORM.Callback().Query().After("gorm:query").Register("test:due_query", count))
	require.NoError(t, db.GORM.Callback().Row().After("gorm:row").Register("test:due_row", count))
	repo := repository.NewCardRepository(db.GORM)
	_, err = repo.FindDueCardsForUser(ctx, domain.UserID(owner), group.ID, domain.NewLearnWindow(time.Now().UTC()), 5)
	require.NoError(t, err)
	require.Equal(t, 1, selects)
}
