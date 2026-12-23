package service

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"backend/internal/domain"
)

func TestComputeWindowedMetrics_Retention(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 7, 18, 3, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name           string
		tallies        []domain.ReviewTally
		retention      float64
		known, reviews int
	}{
		{"hard and easy", []domain.ReviewTally{
			{Known: true, Rating: domain.RatingHard, Count: 20},
			{Known: true, Rating: domain.RatingEasy, Count: 10},
		}, 1, 30, 30},
		{"again lowers retention", []domain.ReviewTally{
			{Known: true, Rating: domain.RatingEasy, Count: 3},
			{Known: true, Rating: domain.RatingAgain, Count: 1},
		}, 0.75, 4, 4},
		{"only learned cards count", []domain.ReviewTally{
			{Rating: domain.RatingAgain, Count: 5},
			{Known: true, Rating: domain.RatingHard, Count: 1},
		}, 1, 1, 6},
		{"no learned cards", []domain.ReviewTally{
			{Rating: domain.RatingEasy, Count: 2},
		}, 0, 0, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := ComputeWindowedMetrics(tc.tallies, now).Days365
			require.Equal(t, tc.retention, got.RetentionRate)
			require.Equal(t, tc.known, got.KnownReviewCount)
			require.Equal(t, tc.reviews, got.ReviewCount)
		})
	}
}

func TestComputeWindowedMetrics_EmptyWindowUsesPlaceholders(t *testing.T) {
	t.Parallel()
	got := ComputeWindowedMetrics(nil, time.Now())
	want := PerformanceMetrics{SuccessRate: 0.5, AvgDifficulty: 0.5, RetentionRate: 0.5}
	require.Equal(t, WindowedMetrics{Days365: want, Days30: want, Days7: want}, got)
}

func TestComputeWindowedMetrics_WindowFlagsSelectTallies(t *testing.T) {
	t.Parallel()
	got := ComputeWindowedMetrics([]domain.ReviewTally{
		{Count: 1},
		{InLast30: true, Count: 2},
		{InLast30: true, InLast7: true, Count: 2},
	}, time.Now())
	require.Equal(t, 5, got.Days365.ReviewCount)
	require.Equal(t, 4, got.Days30.ReviewCount)
	require.Equal(t, 2, got.Days7.ReviewCount)
}

func TestComputeWindowedMetrics_StreakCountsConsecutiveLearnDays(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 7, 18, 3, 0, 0, 0, time.UTC)
	got := ComputeWindowedMetrics([]domain.ReviewTally{
		{LearnDay: domain.LearnDayKey(now), Count: 1},
		{LearnDay: domain.LearnDayKey(now.AddDate(0, 0, -1)), Count: 1},
	}, now)
	require.Equal(t, 2, got.Days365.StudyStreak)
}

// An inclusive 365-day fetch window can intersect 366 learn-days.
func TestStudyStreak_ReturnsUnclampedRunLength(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 7, 18, 3, 0, 0, 0, time.UTC)
	daysSeen := make(map[string]struct{}, 366)
	for day := domain.StartOfLearnDay(now); len(daysSeen) < 366; day = day.AddDate(0, 0, -1) {
		daysSeen[domain.LearnDayKey(day)] = struct{}{}
	}

	require.Equal(t, 366, studyStreak(daysSeen, now))
}
