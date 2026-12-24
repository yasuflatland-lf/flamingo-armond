package repository_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"backend/internal/domain"
	"backend/internal/repository"
)

func TestUserCardFSRSRepository_FindByUserAndCardIDs(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ownerID := insertAuthUser(t, ctx)
	cg := insertCardgroup(t, ctx, ownerID)
	cardRepo := repository.NewCardRepository(testDB.GORM)
	ucsRepo := repository.NewUserCardFSRSRepository(testDB.GORM)

	card := newCard(cg.ID, "front", "back")
	require.NoError(t, cardRepo.Create(ctx, card))

	now := time.Now().UTC().Truncate(time.Microsecond)
	first := domain.NewUserCardFSRSForNewCard(domain.UserID(ownerID), card.ID, now)
	first.State.Reps = 1
	first.State.Due = now.Add(time.Hour)

	require.NoError(t, testDB.GORM.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return upsertUserCardFSRSTx(ctx, tx, first)
	}))

	got, err := ucsRepo.FindByUserAndCardIDs(ctx, ownerID, []string{string(card.ID)})
	require.NoError(t, err)
	require.Len(t, got, 1)
	require.Equal(t, 1, got[string(card.ID)].State.Reps)
	require.True(t, got[string(card.ID)].State.Due.Equal(first.State.Due))

	second := domain.NewUserCardFSRSForNewCard(domain.UserID(ownerID), card.ID, now.Add(time.Minute))
	second.State.Reps = 2
	second.State.Lapses = 1
	second.State.Due = now.Add(24 * time.Hour)
	require.NoError(t, testDB.GORM.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return upsertUserCardFSRSTx(ctx, tx, second)
	}))

	got, err = ucsRepo.FindByUserAndCardIDs(ctx, ownerID, []string{string(card.ID)})
	require.NoError(t, err)
	require.Len(t, got, 1)
	require.Equal(t, 2, got[string(card.ID)].State.Reps)
	require.Equal(t, 1, got[string(card.ID)].State.Lapses)
	require.True(t, got[string(card.ID)].State.Due.Equal(second.State.Due))
}

// Only raw SQL can seed these values because application writes cannot produce them.
func TestUserCardFSRSRepository_FindByUserAndCardIDs_InvalidStabilityOrDifficulty(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ownerID := insertAuthUser(t, ctx)
	cg := insertCardgroup(t, ctx, ownerID)
	cardRepo := repository.NewCardRepository(testDB.GORM)
	ucsRepo := repository.NewUserCardFSRSRepository(testDB.GORM)

	cases := []struct {
		name string
		// SQL literals preserve non-finite values exactly as PostgreSQL stores them.
		stability  string
		difficulty string
		wantErr    string
	}{
		{name: "stability_nan", stability: "'NaN'", difficulty: "5.0", wantErr: "repository: invalid stability value"},
		{name: "stability_positive_infinity", stability: "'Infinity'", difficulty: "5.0", wantErr: "repository: invalid stability value"},
		{name: "stability_negative_infinity", stability: "'-Infinity'", difficulty: "5.0", wantErr: "repository: invalid stability value"},
		{name: "difficulty_nan", stability: "6.9", difficulty: "'NaN'", wantErr: "repository: invalid difficulty value"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			card := newCard(cg.ID, "fsrs-range-"+tc.name, "back")
			require.NoError(t, cardRepo.Create(ctx, card))

			now := time.Now().UTC().Truncate(time.Microsecond)
			_, err := sqlDBHandle(t).ExecContext(ctx,
				`INSERT INTO public.user_card_fsrs
						(user_id, card_id, state, due, stability, difficulty, reps, lapses, last_review, scheduled_days)
					 VALUES ($1, $2, $3, $4, `+tc.stability+`::double precision, `+tc.difficulty+`::double precision, 1, 0, $4, 1)`,
				ownerID, card.ID, int(domain.FSRSPhaseReview), now)
			require.NoError(t, err, "seed an out-of-range scheduling row via raw SQL")

			_, err = ucsRepo.FindByUserAndCardIDs(ctx, ownerID, []string{string(card.ID)})
			require.ErrorContains(t, err, tc.wantErr)
			require.ErrorContains(t, err, string(card.ID), "the rejection must name the offending card")
		})
	}
}

// The composite key starts with user_id, so cascades need a card_id index to avoid full scans.
// SET NULL violates NOT NULL, and RESTRICT blocks cascading deck and user deletions.
func TestUserCardFSRSRepository_OnCardDelete_CascadesFSRSRow(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ownerID := insertAuthUser(t, ctx)
	cg := insertCardgroup(t, ctx, ownerID)
	cardRepo := repository.NewCardRepository(testDB.GORM)
	ucsRepo := repository.NewUserCardFSRSRepository(testDB.GORM)

	card := newCard(cg.ID, "front", "back")
	require.NoError(t, cardRepo.Create(ctx, card))

	now := time.Now().UTC().Truncate(time.Microsecond)
	state := domain.NewUserCardFSRSForNewCard(domain.UserID(ownerID), card.ID, now)
	require.NoError(t, testDB.GORM.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return upsertUserCardFSRSTx(ctx, tx, state)
	}))

	got, err := ucsRepo.FindByUserAndCardIDs(ctx, ownerID, []string{string(card.ID)})
	require.NoError(t, err)
	require.Len(t, got, 1, "expected the FSRS row to exist before card deletion")

	require.NoError(t, cardRepo.Delete(ctx, card.ID))

	got, err = ucsRepo.FindByUserAndCardIDs(ctx, ownerID, []string{string(card.ID)})
	require.NoError(t, err)
	require.Len(t, got, 0, "FSRS row still exists after card deletion: FK is not ON DELETE CASCADE")
}

func TestUserCardFSRSRepository_FindByUserAndCardIDs_ScopesByViewer(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ownerID := insertAuthUser(t, ctx)
	otherUserID := insertAuthUser(t, ctx)
	cg := insertCardgroup(t, ctx, ownerID)
	cardRepo := repository.NewCardRepository(testDB.GORM)
	ucsRepo := repository.NewUserCardFSRSRepository(testDB.GORM)

	card := newCard(cg.ID, "shared", "back")
	require.NoError(t, cardRepo.Create(ctx, card))

	now := time.Now().UTC().Truncate(time.Microsecond)
	ownerState := domain.NewUserCardFSRSForNewCard(domain.UserID(ownerID), card.ID, now)
	ownerState.State.Reps = 1
	otherState := domain.NewUserCardFSRSForNewCard(domain.UserID(otherUserID), card.ID, now)
	otherState.State.Reps = 7

	require.NoError(t, testDB.GORM.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := upsertUserCardFSRSTx(ctx, tx, ownerState); err != nil {
			return err
		}
		return upsertUserCardFSRSTx(ctx, tx, otherState)
	}))

	got, err := ucsRepo.FindByUserAndCardIDs(ctx, ownerID, []string{string(card.ID)})
	require.NoError(t, err)
	require.Len(t, got, 1)
	require.Equal(t, 1, got[string(card.ID)].State.Reps)
}

func TestUserCardFSRSRepository_CountCardsByCardgroupForUser_ScopesByOwner(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ownerID := insertAuthUser(t, ctx)
	otherUserID := insertAuthUser(t, ctx)
	cgA := insertCardgroupForUser(t, ctx, ownerID, "Count Deck A")
	cgB := insertCardgroupForUser(t, ctx, ownerID, "Count Deck B")
	cgEmpty := insertCardgroupForUser(t, ctx, ownerID, "Count Deck Empty")
	cgOther := insertCardgroupForUser(t, ctx, otherUserID, "Other Count Deck")
	cardRepo := repository.NewCardRepository(testDB.GORM)
	ucsRepo := repository.NewUserCardFSRSRepository(testDB.GORM)

	require.NoError(t, cardRepo.Create(ctx, newCard(domain.CardgroupID(cgA), "a1", "back")))
	require.NoError(t, cardRepo.Create(ctx, newCard(domain.CardgroupID(cgA), "a2", "back")))
	require.NoError(t, cardRepo.Create(ctx, newCard(domain.CardgroupID(cgB), "b1", "back")))
	require.NoError(t, cardRepo.Create(ctx, newCard(domain.CardgroupID(cgOther), "o1", "back")))

	totals, err := ucsRepo.CountCardsByCardgroupForUser(ctx, domain.UserID(ownerID))
	require.NoError(t, err)
	require.Len(t, totals, 3)
	require.Equal(t, 2, totals[domain.CardgroupID(cgA)])
	require.Equal(t, 1, totals[domain.CardgroupID(cgB)], "a deck with zero studied cards still reports its total")
	require.NotContains(t, totals, domain.CardgroupID(cgOther), "another user's deck must never leak")
	require.Contains(t, totals, domain.CardgroupID(cgEmpty))
	require.Equal(t, 0, totals[domain.CardgroupID(cgEmpty)])
}

func upsertUserCardFSRSTx(ctx context.Context, tx *gorm.DB, ucs *domain.UserCardFSRS) error {
	f := ucs.State
	return tx.WithContext(ctx).Exec(`
 INSERT INTO user_card_fsrs (user_id,card_id,state,due,stability,difficulty,reps,lapses,last_review,scheduled_days,created_at)
 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
 ON CONFLICT (user_id,card_id) DO UPDATE SET
 state=EXCLUDED.state, due=EXCLUDED.due, stability=EXCLUDED.stability, difficulty=EXCLUDED.difficulty,
 reps=EXCLUDED.reps, lapses=EXCLUDED.lapses, last_review=EXCLUDED.last_review, scheduled_days=EXCLUDED.scheduled_days`,
		ucs.UserID, ucs.CardID, f.Phase, f.Due, f.Stability, f.Difficulty, f.Reps, f.Lapses, f.LastReview, f.ScheduledDays, ucs.CreatedAt).Error
}
