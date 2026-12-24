package repository_test

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"backend/internal/domain"
	"backend/internal/repository"
)

func insertSwipeRecord(ctx context.Context, tx *gorm.DB, sr *domain.SwipeRecord) error {
	return tx.WithContext(ctx).Exec(`
 INSERT INTO swipe_records (id,user_id,card_id,cardgroup_id,rating,reviewed_at,difficulty,phase_before,stability_before,due_before)
 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, sr.ID, sr.UserID, sr.CardID, sr.CardgroupID, sr.Rating, sr.ReviewedAt, sr.DifficultyAfter, sr.PhaseBefore, sr.StabilityBefore, sr.DueBefore).Error
}

func swipeReviewFixture(t *testing.T, ctx context.Context) domain.CardReview {
	t.Helper()
	ownerID := insertAuthUser(t, ctx)
	cg := insertCardgroup(t, ctx, ownerID)
	card := newCard(cg.ID, "front", "back")
	require.NoError(t, repository.NewCardRepository(testDB.GORM).Create(ctx, card))
	now := time.Now().UTC().Truncate(time.Microsecond)
	schedule := domain.NewUserCardFSRSForNewCard(domain.UserID(ownerID), card.ID, now)
	before := schedule.State
	before.Phase = domain.FSRSPhaseReview
	before.Stability = 6.6
	before.Due = now.Add(3 * 24 * time.Hour)
	sr, err := domain.NewSwipeRecord(schedule.UserID, card.ID, cg.ID, domain.RatingEasy, now, before, schedule.State.Difficulty)
	require.NoError(t, err)
	return domain.CardReview{Admission: domain.ReviewAccepted, Schedule: schedule, Record: sr}
}

func TestSwipeRecordRepository_SaveReviewTx_WritesBoth(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	review := swipeReviewFixture(t, ctx)
	repo := repository.NewSwipeRecordRepository(testDB.GORM)
	fsrs := repository.NewUserCardFSRSRepository(testDB.GORM)
	sr := review.Record
	created := review.Schedule.CreatedAt
	saveAndCheck := func(count int64) {
		t.Helper()
		require.NoError(t, repo.SaveReviewTx(ctx, repository.NewTxForTest(testDB.GORM), review))
		got, err := fsrs.FindByUserAndCardIDs(ctx, string(sr.UserID), []string{string(sr.CardID)})
		require.NoError(t, err)
		actual := got[string(sr.CardID)]
		require.NotNil(t, actual)
		require.True(t, created.Equal(actual.CreatedAt))
		want := review.Schedule.State
		actual.State.Due = actual.State.Due.UTC()
		actual.State.LastReview = actual.State.LastReview.UTC()
		require.Equal(t, want, actual.State)
		var n int64
		require.NoError(t, testDB.GORM.Table("swipe_records").Where("user_id = ? AND card_id = ?", sr.UserID, sr.CardID).Count(&n).Error)
		require.Equal(t, count, n)
	}
	saveAndCheck(1)
	next := created.Add(24 * time.Hour)
	record, err := domain.NewSwipeRecord(sr.UserID, sr.CardID, sr.CardgroupID, domain.RatingGood, next, review.Schedule.State, 4)
	require.NoError(t, err)
	review.Record = record
	review.Schedule.CreatedAt = next
	review.Schedule.State = domain.FSRSState{Phase: domain.FSRSPhaseReview, Due: next.Add(48 * time.Hour), Stability: 3, Difficulty: 4, Reps: 2, Lapses: 1, LastReview: next, ScheduledDays: 2}
	saveAndCheck(2)

	var rows []struct {
		Difficulty      float64
		ReviewedAt      time.Time
		ID              string
		CardgroupID     string
		Rating          int
		PhaseBefore     int16
		StabilityBefore float64
		DueBefore       time.Time
	}
	require.NoError(t, testDB.GORM.WithContext(ctx).Table("swipe_records").
		Where("id = ?", sr.ID).Find(&rows).Error)
	require.Len(t, rows, 1)
	require.Equal(t, sr.ID, rows[0].ID)
	require.Equal(t, string(sr.CardgroupID), rows[0].CardgroupID)
	require.Equal(t, int(domain.RatingEasy), rows[0].Rating)
	require.Equal(t, int16(domain.FSRSPhaseReview), rows[0].PhaseBefore)
	require.InDelta(t, 6.6, rows[0].StabilityBefore, 0.000000001)
	require.True(t, sr.DueBefore.Equal(rows[0].DueBefore))

	require.Equal(t, sr.DifficultyAfter, rows[0].Difficulty)
	require.True(t, sr.ReviewedAt.Equal(rows[0].ReviewedAt))
}

func TestSwipeRecordRepository_OnDeleteCard_KeepsRecordAndNullsCard(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	sr := swipeReviewFixture(t, ctx).Record
	require.NoError(t, insertSwipeRecord(ctx, testDB.GORM, sr))

	db := sqlDBHandle(t)
	_, err := db.ExecContext(ctx, `DELETE FROM public.cards WHERE id = $1`, sr.CardID)
	require.NoError(t, err)
	var missingCard bool
	var groupID string
	require.NoError(t, db.QueryRowContext(ctx,
		`SELECT card_id IS NULL, cardgroup_id FROM public.swipe_records WHERE id = $1`, sr.ID).
		Scan(&missingCard, &groupID))
	require.True(t, missingCard)
	require.Equal(t, string(sr.CardgroupID), groupID)
}

func TestSwipeRecordRepository_OnDeleteCardgroup_KeepsRecordAndNullsBoth(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	sr := swipeReviewFixture(t, ctx).Record
	require.NoError(t, insertSwipeRecord(ctx, testDB.GORM, sr))

	db := sqlDBHandle(t)
	_, err := db.ExecContext(ctx, `DELETE FROM public.cardgroups WHERE id = $1`, string(sr.CardgroupID))
	require.NoError(t, err)
	var missingCard, missingGroup bool
	require.NoError(t, db.QueryRowContext(ctx,
		`SELECT card_id IS NULL, cardgroup_id IS NULL FROM public.swipe_records WHERE id = $1`, sr.ID).
		Scan(&missingCard, &missingGroup))
	require.True(t, missingCard)
	require.True(t, missingGroup)
}

func TestSwipeRecordRepository_OnDeleteCardgroup_KeepsTallies(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	window := tallyWindow()
	first := domain.StartOfLearnDay(window.Since7)
	var reviews []domain.SwipeRecord
	var days []string
	for i := range 3 {
		at := first.AddDate(0, 0, i).Add(time.Hour)
		reviews = append(reviews, tallyReview(at))
		days = append(days, domain.LearnDayKey(at))
	}
	userID, _ := seedTallyReviews(t, reviews...)
	repo := repository.NewSwipeRecordRepository(testDB.GORM)
	before, err := repo.TallyReviewsByUser(ctx, domain.UserID(userID), window)
	require.NoError(t, err)
	var gotDays []string
	var total int
	for _, tally := range before {
		gotDays = append(gotDays, tally.LearnDay)
		total += tally.Count
	}
	require.ElementsMatch(t, days, gotDays)
	require.Equal(t, 3, total)

	result, err := sqlDBHandle(t).ExecContext(ctx,
		`DELETE FROM public.cardgroups WHERE id = $1`, string(reviews[0].CardgroupID))
	require.NoError(t, err)
	deleted, err := result.RowsAffected()
	require.NoError(t, err)
	require.EqualValues(t, 1, deleted)
	after, err := repo.TallyReviewsByUser(ctx, domain.UserID(userID), window)
	require.NoError(t, err)
	require.ElementsMatch(t, before, after)
}

func TestSwipeRecordRepository_OnDeleteUser_DeletesRecords(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	sr := swipeReviewFixture(t, ctx).Record
	require.NoError(t, insertSwipeRecord(ctx, testDB.GORM, sr))

	db := sqlDBHandle(t)
	_, err := db.ExecContext(ctx, `DELETE FROM auth.users WHERE id = $1`, string(sr.UserID))
	require.NoError(t, err)
	var count int
	require.NoError(t, db.QueryRowContext(ctx,
		`SELECT count(*) FROM public.swipe_records WHERE id = $1`, sr.ID).Scan(&count))
	require.Zero(t, count)
}

func TestSwipeRecordRepository_SaveReviewTx_FailureWritesNothing(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	review := swipeReviewFixture(t, ctx)
	review.Record.CardgroupID = "00000000-0000-0000-0000-000000000000"
	// Use autocommit so an outer rollback cannot mask a partial write.
	err := repository.NewSwipeRecordRepository(testDB.GORM).SaveReviewTx(ctx, repository.NewTxForTest(testDB.GORM), review)
	var pgErr *pgconn.PgError
	require.ErrorAs(t, err, &pgErr)
	require.Equal(t, "23503", pgErr.Code)
	for _, table := range []string{"user_card_fsrs", "swipe_records"} {
		var n int64
		require.NoError(t, testDB.GORM.Table(table).Where("card_id = ?", review.Record.CardID).Count(&n).Error)
		require.Zero(t, n)
	}
}

func TestSwipeRecordRepository_SaveReviewTx_RejectsUnacceptedReview(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	review := swipeReviewFixture(t, ctx)
	repo := repository.NewSwipeRecordRepository(testDB.GORM)
	require.Error(t, repo.SaveReviewTx(ctx, repository.NewTxForTest(testDB.GORM), domain.CardReview{Record: review.Record}))
	require.Error(t, repo.SaveReviewTx(ctx, repository.NewTxForTest(testDB.GORM), domain.CardReview{Schedule: review.Schedule}))
	for _, table := range []string{"user_card_fsrs", "swipe_records"} {
		var n int64
		require.NoError(t, testDB.GORM.Table(table).Where("card_id = ?", review.Record.CardID).Count(&n).Error)
		require.Zero(t, n)
	}
}
