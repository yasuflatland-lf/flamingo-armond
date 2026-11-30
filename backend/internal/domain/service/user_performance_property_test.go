package service

import (
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"

	"backend/internal/domain"
)

func drawMetricsNow(t *rapid.T) time.Time {
	midnight := domain.StartOfLearnDay(time.Date(2026, 4, 30, 0, 0, 0, 0, time.UTC))
	return midnight.Add(time.Duration(rapid.IntRange(0, 86400-1).Draw(t, "secondOfDay")) * time.Second)
}

func genSwipes(now time.Time) *rapid.Generator[[]domain.SwipeRecord] {
	const daySeconds = 24 * 60 * 60
	const learned = domain.LearnedStabilityDays
	stability := rapid.OneOf(rapid.Float64Range(0, 40), rapid.SampledFrom([]float64{learned - 0.1, learned, learned + 0.1}))
	return rapid.SliceOfN(rapid.Custom(func(t *rapid.T) domain.SwipeRecord {
		var reviewed, due time.Time
		if rapid.IntRange(0, 3).Draw(t, "dueDayCase") == 0 {
			daysAgo := rapid.IntRange(0, 39).Draw(t, "daysAgo")
			midnight := domain.StartOfLearnDay(now).AddDate(0, 0, -daysAgo)
			due = midnight.Add(-time.Hour)
			reviewed = midnight
			if rapid.Bool().Draw(t, "beforeMidnight") {
				reviewed = reviewed.Add(-time.Microsecond)
			}
		} else {
			age := rapid.IntRange(0, 40*daySeconds).Draw(t, "ageSeconds")
			offset := rapid.IntRange(-5*daySeconds, 5*daySeconds).Draw(t, "dueOffsetSeconds")
			reviewed = now.Add(-time.Duration(age) * time.Second)
			due = reviewed.Add(time.Duration(offset) * time.Second)
		}
		return domain.SwipeRecord{
			ReviewedAt:      reviewed,
			DueBefore:       due,
			Rating:          domain.Rating(rapid.IntRange(int(domain.RatingAgain), int(domain.RatingEasy)).Draw(t, "rating")),
			PhaseBefore:     domain.FSRSPhase(rapid.IntRange(int(domain.FSRSPhaseNew), int(domain.FSRSPhaseRelearning)).Draw(t, "phase")),
			DifficultyAfter: rapid.Float64Range(-1, 12).Draw(t, "difficulty"),
			StabilityBefore: stability.Draw(t, "stability"),
		}
	}), 0, 20)
}

func requireMetrics(t *rapid.T, want, got PerformanceMetrics) {
	t.Helper()
	require.InDelta(t, want.SuccessRate, got.SuccessRate, 1e-9, "SuccessRate")
	require.InDelta(t, want.AvgDifficulty, got.AvgDifficulty, 1e-9, "AvgDifficulty")
	require.InDelta(t, want.RetentionRate, got.RetentionRate, 1e-9, "RetentionRate")
	require.InDelta(t, want.LapseRate, got.LapseRate, 1e-9, "LapseRate")
	require.Equal(t, want.ReviewCount, got.ReviewCount, "ReviewCount")
	require.Equal(t, want.KnownReviewCount, got.KnownReviewCount, "KnownReviewCount")
	require.Equal(t, want.StudyStreak, got.StudyStreak, "StudyStreak")
}

func TestComputeMetrics_Property_MatchesReferenceModel(t *testing.T) {
	t.Parallel()
	rapid.Check(t, func(t *rapid.T) {
		now := drawMetricsNow(t)
		swipes := genSwipes(now).Draw(t, "swipes")
		got := ComputeMetrics(swipes, now)
		if len(swipes) == 0 {
			requireMetrics(t, PerformanceMetrics{SuccessRate: 0.5, AvgDifficulty: 0.5, RetentionRate: 0.5, LapseRate: 0.5}, got)
			return
		}

		want := PerformanceMetrics{ReviewCount: len(swipes)}
		studied := map[string]bool{}
		var successes, recalls, lapses int
		var difficulty float64
		for _, s := range swipes {
			studied[domain.LearnDayKey(s.ReviewedAt)] = true
			difficulty += min(1, max(0, s.DifficultyAfter/10))
			if s.Rating >= domain.RatingGood {
				successes++
			}
			if s.PhaseBefore == domain.FSRSPhaseReview && s.StabilityBefore >= domain.LearnedStabilityDays {
				want.KnownReviewCount++
				if s.Rating == domain.RatingAgain {
					lapses++
				} else if s.ReviewedAt.Compare(domain.EndOfLearnDay(s.DueBefore)) < 0 {
					recalls++
				}
			}
		}
		want.SuccessRate = float64(successes) / float64(len(swipes))
		want.AvgDifficulty = difficulty / float64(len(swipes))
		if want.KnownReviewCount > 0 {
			want.RetentionRate = float64(recalls) / float64(want.KnownReviewCount)
			want.LapseRate = float64(lapses) / float64(want.KnownReviewCount)
		}
		for day := domain.StartOfLearnDay(now); studied[domain.LearnDayKey(day)]; day = day.AddDate(0, 0, -1) {
			want.StudyStreak++
		}
		requireMetrics(t, want, got)
	})
}

func TestComputeMetrics_Property_Invariants(t *testing.T) {
	t.Parallel()
	rapid.Check(t, func(t *rapid.T) {
		now := drawMetricsNow(t)
		swipes := genSwipes(now).Draw(t, "swipes")
		got := ComputeMetrics(swipes, now)
		for _, rate := range []float64{got.SuccessRate, got.AvgDifficulty, got.RetentionRate, got.LapseRate} {
			require.GreaterOrEqual(t, rate, 0.0)
			require.LessOrEqual(t, rate, 1.0)
		}
		require.LessOrEqual(t, got.KnownReviewCount, got.ReviewCount)
		if got.KnownReviewCount > 0 {
			require.LessOrEqual(t, got.RetentionRate+got.LapseRate, 1.0)
		}
		reversed := slices.Clone(swipes)
		slices.Reverse(reversed)
		requireMetrics(t, got, ComputeMetrics(reversed, now))
	})
}

func TestComputeWindowedMetrics_Property_WindowsAreFilteredMetrics(t *testing.T) {
	t.Parallel()
	rapid.Check(t, func(t *rapid.T) {
		now := drawMetricsNow(t)
		swipes := genSwipes(now).Draw(t, "swipes")
		got := ComputeWindowedMetrics(swipes, now)
		full := ComputeMetrics(swipes, now)
		requireMetrics(t, full, got.Days365)
		for _, window := range []struct {
			days    int
			metrics PerformanceMetrics
		}{{7, got.Days7}, {30, got.Days30}} {
			cutoff := now.AddDate(0, 0, -window.days)
			var filtered []domain.SwipeRecord
			for _, s := range swipes {
				if s.ReviewedAt.Compare(cutoff) >= 0 {
					filtered = append(filtered, s)
				}
			}
			want := ComputeMetrics(filtered, now)
			want.StudyStreak = full.StudyStreak
			requireMetrics(t, want, window.metrics)
		}
		require.LessOrEqual(t, got.Days7.ReviewCount, got.Days30.ReviewCount)
		require.LessOrEqual(t, got.Days30.ReviewCount, got.Days365.ReviewCount)
	})
}
