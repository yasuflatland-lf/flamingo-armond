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

func genTallies(now time.Time) *rapid.Generator[[]domain.ReviewTally] {
	return rapid.SliceOfN(rapid.Custom(func(t *rapid.T) domain.ReviewTally {
		daysAgo := rapid.IntRange(0, 40).Draw(t, "daysAgo")
		week := rapid.Bool().Draw(t, "week")
		count := rapid.IntRange(1, 5).Draw(t, "count")
		return domain.ReviewTally{
			LearnDay:      domain.LearnDayKey(now.AddDate(0, 0, -daysAgo)),
			InLast7:       week,
			InLast30:      week || rapid.Bool().Draw(t, "month"),
			Rating:        domain.Rating(rapid.IntRange(1, 4).Draw(t, "rating")),
			Known:         rapid.Bool().Draw(t, "known"),
			Count:         count,
			DifficultySum: float64(count) * rapid.Float64Range(0, 1).Draw(t, "difficulty"),
		}
	}), 0, 20)
}

func requireMetrics(t *rapid.T, want, got PerformanceMetrics) {
	t.Helper()
	require.InDelta(t, want.SuccessRate, got.SuccessRate, 1e-9, "SuccessRate")
	require.InDelta(t, want.AvgDifficulty, got.AvgDifficulty, 1e-9, "AvgDifficulty")
	require.InDelta(t, want.RetentionRate, got.RetentionRate, 1e-9, "RetentionRate")
	require.Equal(t, want.ReviewCount, got.ReviewCount, "ReviewCount")
	require.Equal(t, want.KnownReviewCount, got.KnownReviewCount, "KnownReviewCount")
	require.Equal(t, want.StudyStreak, got.StudyStreak, "StudyStreak")
}

func TestComputeWindowedMetrics_Property_Invariants(t *testing.T) {
	t.Parallel()
	rapid.Check(t, func(t *rapid.T) {
		now := drawMetricsNow(t)
		rows := genTallies(now).Draw(t, "tallies")
		got := ComputeWindowedMetrics(rows, now)
		var reviews, known int
		for _, row := range rows {
			reviews += row.Count
			if row.Known {
				known += row.Count
			}
		}
		require.Equal(t, reviews, got.Days365.ReviewCount)
		require.Equal(t, known, got.Days365.KnownReviewCount)
		for _, m := range []PerformanceMetrics{got.Days365, got.Days30, got.Days7} {
			for _, rate := range []float64{m.SuccessRate, m.AvgDifficulty, m.RetentionRate} {
				require.GreaterOrEqual(t, rate, 0.0)
				require.LessOrEqual(t, rate, 1.0)
			}
		}
		check := func(changed []domain.ReviewTally) {
			other := ComputeWindowedMetrics(changed, now)
			requireMetrics(t, got.Days365, other.Days365)
			requireMetrics(t, got.Days30, other.Days30)
			requireMetrics(t, got.Days7, other.Days7)
		}
		reversed := slices.Clone(rows)
		slices.Reverse(reversed)
		check(reversed)
		for i, row := range rows {
			if row.Count < 2 {
				continue
			}
			part := row
			part.Count = 1
			part.DifficultySum /= float64(row.Count)
			row.Count--
			row.DifficultySum -= part.DifficultySum
			check(slices.Replace(rows, i, i+1, part, row))
			break
		}
	})
}

func TestComputeWindowedMetrics_Property_WindowsAreFilteredMetrics(t *testing.T) {
	t.Parallel()
	rapid.Check(t, func(t *rapid.T) {
		now := drawMetricsNow(t)
		rows := genTallies(now).Draw(t, "tallies")
		got := ComputeWindowedMetrics(rows, now)
		require.LessOrEqual(t, got.Days7.ReviewCount, got.Days30.ReviewCount)
		require.LessOrEqual(t, got.Days30.ReviewCount, got.Days365.ReviewCount)
		var week, month []domain.ReviewTally
		for _, row := range rows {
			if row.InLast7 {
				week = append(week, row)
			}
			if row.InLast30 {
				month = append(month, row)
			}
		}
		check := func(filtered []domain.ReviewTally, actual PerformanceMetrics) {
			want := ComputeWindowedMetrics(filtered, now).Days365
			want.StudyStreak = got.Days365.StudyStreak
			requireMetrics(t, want, actual)
		}
		check(week, got.Days7)
		check(month, got.Days30)
	})
}
