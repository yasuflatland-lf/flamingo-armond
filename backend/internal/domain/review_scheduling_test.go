package domain

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestFSRSGradeFor(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		rating Rating
		want   FSRSGrade
	}{
		{RatingAgain, FSRSGradeAgain},
		{RatingHard, FSRSGradeHard},
		{RatingGood, FSRSGradeGood},
		{RatingEasy, FSRSGradeGood},
	} {
		require.Equal(t, tc.want, FSRSGradeFor(tc.rating), "rating %d", tc.rating)
	}
}

func TestRescheduleAfterAgain_AgainIsDueNextDay(t *testing.T) {
	t.Parallel()
	reviewedAt := time.Date(2026, 4, 26, 12, 30, 0, 0, time.UTC)
	next := FSRSState{
		ScheduledDays: 180,
		Due:           reviewedAt.Add(180 * 24 * time.Hour),
		Stability:     195.5,
		Difficulty:    4.5,
		Reps:          12,
		Lapses:        2,
		Phase:         FSRSPhaseReview,
		LastReview:    reviewedAt,
	}
	want := next
	want.ScheduledDays = 1
	want.Due = reviewedAt.Add(24 * time.Hour)
	require.Equal(t, want, RescheduleAfterAgain(next, RatingAgain, reviewedAt))
}

func TestRescheduleAfterAgain_OtherRatingsUnchanged(t *testing.T) {
	t.Parallel()
	reviewedAt := time.Date(2026, 4, 26, 12, 30, 0, 0, time.UTC)
	next := FSRSState{
		ScheduledDays: 14,
		Due:           reviewedAt.Add(14 * 24 * time.Hour),
		LastReview:    reviewedAt,
		Phase:         FSRSPhaseReview,
		Stability:     13.8,
		Difficulty:    3,
		Reps:          2,
	}
	for _, r := range []Rating{RatingHard, RatingGood, RatingEasy} {
		require.Equal(t, next, RescheduleAfterAgain(next, r, reviewedAt), "rating %d", r)
	}
}
