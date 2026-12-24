package repository_test

import (
	"context"
	"math"
	"math/rand/v2"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"backend/internal/domain"
	"backend/internal/domain/service"
	"backend/internal/repository"
)

func tallyNow() time.Time {
	return time.Date(2026, 7, 18, 3, 0, 0, 0, time.UTC)
}

func tallyWindow() domain.ReviewTallyWindow {
	return service.NewReviewTallyWindow(tallyNow(), 365)
}

func tallyReview(at time.Time) domain.SwipeRecord {
	return domain.SwipeRecord{ReviewedAt: at, DueBefore: at, Rating: domain.RatingGood,
		PhaseBefore: domain.FSRSPhaseReview, StabilityBefore: domain.LearnedStabilityDays, DifficultyAfter: 1}
}

func seedTallyReviews(t *testing.T, reviews ...domain.SwipeRecord) (string, string) {
	t.Helper()
	ctx := context.Background()
	owner := insertAuthUser(t, ctx)
	cg := insertCardgroup(t, ctx, owner)
	card := newCard(cg.ID, "tally front", "back")
	require.NoError(t, repository.NewCardRepository(testDB.GORM).Create(ctx, card))
	require.NoError(t, testDB.GORM.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for i := range reviews {
			id, err := domain.NewID()
			if err != nil {
				return err
			}
			r := &reviews[i]
			r.ID = id
			r.UserID = domain.UserID(owner)
			r.CardID = card.ID
			r.CardgroupID = cg.ID
			if err := insertSwipeRecord(ctx, tx, r); err != nil {
				return err
			}
		}
		return nil
	}))
	return owner, reviews[0].ID
}

func TestTallyReviewsByUser_Property_MatchesReferenceModel(t *testing.T) {
	t.Parallel()
	w := tallyWindow()
	var reviews []domain.SwipeRecord
	for _, cutoff := range []time.Time{w.Since, w.Since30, w.Since7} {
		for _, delta := range []time.Duration{-time.Microsecond, 0, time.Microsecond} {
			reviews = append(reviews, tallyReview(cutoff.Add(delta)))
		}
	}
	midnight := domain.StartOfLearnDay(w.Since7)
	for _, delta := range []time.Duration{-time.Microsecond, 0, time.Microsecond} {
		r := tallyReview(midnight.Add(delta))
		reviews = append(reviews, r)
	}
	const learned = domain.LearnedStabilityDays
	for i, tc := range []struct {
		phase                 domain.FSRSPhase
		stability, difficulty float64
	}{
		{domain.FSRSPhaseReview, learned - 0.1, -1},
		{domain.FSRSPhaseReview, learned, 1},
		{domain.FSRSPhaseNew, learned, 10},
		{domain.FSRSPhaseReview, learned + 0.1, 12},
	} {
		r := tallyReview(w.Since.AddDate(0, 0, i+1))
		r.PhaseBefore, r.StabilityBefore, r.DifficultyAfter = tc.phase, tc.stability, tc.difficulty
		reviews = append(reviews, r)
	}

	rng := rand.New(rand.NewPCG(42, 17))
	for range 300 {
		at := w.Since30.Add(time.Duration(rng.IntN(32*86400)-86400) * time.Second)
		r := tallyReview(at)
		r.Rating = domain.Rating(1 + rng.IntN(4))
		r.PhaseBefore = domain.FSRSPhase(rng.IntN(4))
		r.StabilityBefore = learned + float64(rng.IntN(3)-1)/10
		r.DifficultyAfter = rng.Float64()*14 - 2
		reviews = append(reviews, r)
	}

	want := map[domain.ReviewTally]domain.ReviewTally{}
	for _, r := range reviews {
		if r.ReviewedAt.Before(w.Since) {
			continue
		}
		key := domain.ReviewTally{
			LearnDay: domain.LearnDayKey(r.ReviewedAt), Rating: r.Rating,
			InLast30: !r.ReviewedAt.Before(w.Since30), InLast7: !r.ReviewedAt.Before(w.Since7),
			Known: r.IsLearnedCardReview(),
		}
		group := want[key]
		group.Count++
		group.DifficultySum += min(1, max(0, r.DifficultyAfter/10))
		want[key] = group
	}
	owner, _ := seedTallyReviews(t, reviews...)
	got, err := repository.NewSwipeRecordRepository(testDB.GORM).TallyReviewsByUser(context.Background(), domain.UserID(owner), w)
	require.NoError(t, err)
	require.Len(t, got, len(want))
	for _, row := range got {
		key := row
		key.Count, key.DifficultySum = 0, 0
		expected, ok := want[key]
		require.True(t, ok, "unexpected or duplicate group %+v", row)
		require.Equal(t, expected.Count, row.Count)
		require.InDelta(t, expected.DifficultySum, row.DifficultySum, 1e-9)
		delete(want, key)
	}
}

func TestTallyReviewsByUser_OverdueRecallsCountAsRetained(t *testing.T) {
	t.Parallel()
	now := tallyNow()
	reviews := make([]domain.SwipeRecord, 30)
	for i := range reviews {
		r := tallyReview(now.Add(-time.Duration(i) * time.Minute))
		r.DueBefore = r.ReviewedAt.Add(-72 * time.Hour)
		r.Rating = domain.RatingHard
		if i%2 == 1 {
			r.Rating = domain.RatingEasy
		}
		reviews[i] = r
	}
	owner, _ := seedTallyReviews(t, reviews...)
	tallies, err := repository.NewSwipeRecordRepository(testDB.GORM).TallyReviewsByUser(context.Background(), domain.UserID(owner), tallyWindow())
	require.NoError(t, err)
	got := service.ComputeWindowedMetrics(tallies).Days365
	require.Equal(t, 1.0, got.RetentionRate)
	require.Equal(t, 30, got.KnownReviewCount)
}

func TestTallyReviewsByUser_IgnoresSessionTimeZone(t *testing.T) {
	t.Parallel()
	w := tallyWindow()
	r := tallyReview(domain.StartOfLearnDay(w.Since7))
	owner, _ := seedTallyReviews(t, r)
	ctx := context.Background()
	tx := testDB.GORM.WithContext(ctx).Begin()
	require.NoError(t, tx.Error)
	defer tx.Rollback()
	repo := repository.NewSwipeRecordRepository(tx)
	require.NoError(t, tx.Exec("SET LOCAL TIME ZONE 'UTC'").Error)
	first, err := repo.TallyReviewsByUser(ctx, domain.UserID(owner), w)
	require.NoError(t, err)
	require.Len(t, first, 1)
	require.Equal(t, domain.LearnDayKey(r.ReviewedAt), first[0].LearnDay)
	require.NoError(t, tx.Exec("SET LOCAL TIME ZONE 'America/Los_Angeles'").Error)
	second, err := repo.TallyReviewsByUser(ctx, domain.UserID(owner), w)
	require.NoError(t, err)
	require.Equal(t, first, second)
}

func TestTallyReviewsByUser_InvalidRowErrors(t *testing.T) {
	t.Parallel()
	w := tallyWindow()
	for _, tc := range []struct {
		name       string
		phase      domain.FSRSPhase
		difficulty float64
	}{
		{"negative phase", -1, 5}, {"high phase", 99, 5},
		{"NaN", domain.FSRSPhaseReview, math.NaN()},
		{"positive infinity", domain.FSRSPhaseReview, math.Inf(1)},
		{"negative infinity", domain.FSRSPhaseReview, math.Inf(-1)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := tallyReview(w.Since7)
			r.PhaseBefore, r.DifficultyAfter = tc.phase, tc.difficulty
			owner, id := seedTallyReviews(t, r, tallyReview(w.Since30))
			got, err := repository.NewSwipeRecordRepository(testDB.GORM).TallyReviewsByUser(context.Background(), domain.UserID(owner), w)
			require.ErrorContains(t, err, id)
			require.Nil(t, got)
		})
	}
}

func TestTallyReviewsByUser_NaNStabilityIsNotKnown(t *testing.T) {
	t.Parallel()
	w := tallyWindow()
	r := tallyReview(w.Since7)
	r.StabilityBefore = math.NaN()
	owner, _ := seedTallyReviews(t, r)
	got, err := repository.NewSwipeRecordRepository(testDB.GORM).TallyReviewsByUser(context.Background(), domain.UserID(owner), w)
	require.NoError(t, err)
	require.Len(t, got, 1)
	require.Equal(t, r.IsLearnedCardReview(), got[0].Known)
}

func TestTallyReviewsByUser_ScopesByUser(t *testing.T) {
	t.Parallel()
	w := tallyWindow()
	r := tallyReview(w.Since)
	owner, _ := seedTallyReviews(t, r)
	seedTallyReviews(t, r)
	got, err := repository.NewSwipeRecordRepository(testDB.GORM).TallyReviewsByUser(context.Background(), domain.UserID(owner), w)
	require.NoError(t, err)
	require.Len(t, got, 1)
	require.Equal(t, 1, got[0].Count)
}
