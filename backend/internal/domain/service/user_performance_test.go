package service

import (
	"testing"

	"github.com/stretchr/testify/require"

	"backend/internal/domain"
)

func TestComputeWindowedMetrics_Retention(t *testing.T) {
	t.Parallel()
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
			got := ComputeWindowedMetrics(tc.tallies).Days365
			require.Equal(t, tc.retention, got.RetentionRate)
			require.Equal(t, tc.known, got.KnownReviewCount)
			require.Equal(t, tc.reviews, got.ReviewCount)
		})
	}
}

func TestComputeWindowedMetrics_EmptyWindowUsesPlaceholders(t *testing.T) {
	t.Parallel()
	got := ComputeWindowedMetrics(nil)
	want := PerformanceMetrics{SuccessRate: 0.5, AvgDifficulty: 0.5, RetentionRate: 0.5}
	require.Equal(t, WindowedMetrics{Days365: want, Days30: want, Days7: want}, got)
}

func TestComputeWindowedMetrics_WindowFlagsSelectTallies(t *testing.T) {
	t.Parallel()
	got := ComputeWindowedMetrics([]domain.ReviewTally{
		{Count: 1},
		{InLast30: true, Count: 2},
		{InLast30: true, InLast7: true, Count: 2},
	})
	require.Equal(t, 5, got.Days365.ReviewCount)
	require.Equal(t, 4, got.Days30.ReviewCount)
	require.Equal(t, 2, got.Days7.ReviewCount)
}
