package domain

import (
	"math"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestNewSwipeRecord(t *testing.T) {
	t.Parallel()

	reviewedAt := time.Date(2026, 4, 30, 12, 0, 0, 0, time.UTC)
	stateBefore := NewFSRSStateForNewCard(reviewedAt)
	stateBefore.Phase = FSRSPhaseReview
	stateBefore.ScheduledDays = 7
	stateBefore.Stability = 6.6
	stateBefore.Due = reviewedAt.Add(7 * 24 * time.Hour)
	stateAfter := NewFSRSStateForNewCard(reviewedAt)
	stateAfter.Difficulty = 7.25

	first, err := NewSwipeRecord("user-1", "card-1", CardgroupID("cg-1"), RatingEasy, reviewedAt, stateBefore, stateAfter.Difficulty)
	require.NoError(t, err)
	second, err := NewSwipeRecord("user-1", "card-1", CardgroupID("cg-1"), RatingEasy, reviewedAt, stateBefore, stateAfter.Difficulty)
	require.NoError(t, err)

	require.NotEmpty(t, first.ID)
	require.NotEqual(t, first.ID, second.ID)
	require.Equal(t, UserID("user-1"), first.UserID)
	require.Equal(t, CardID("card-1"), first.CardID)
	require.Equal(t, CardgroupID("cg-1"), first.CardgroupID)
	require.Equal(t, RatingEasy, first.Rating)
	require.Equal(t, reviewedAt, first.ReviewedAt)
	require.Equal(t, stateAfter.Difficulty, first.DifficultyAfter)

	require.Equal(t, FSRSPhaseReview, first.PhaseBefore)
	require.InDelta(t, 6.6, first.StabilityBefore, 0.000000001)
	require.Equal(t, stateBefore.Due, first.DueBefore)
}

func TestNewSwipeRecord_EmptyCardgroupID(t *testing.T) {
	t.Parallel()

	reviewedAt := time.Date(2026, 4, 30, 12, 0, 0, 0, time.UTC)
	state := NewFSRSStateForNewCard(reviewedAt)

	_, err := NewSwipeRecord("user-1", "card-1", CardgroupID(""), RatingEasy, reviewedAt, state, state.Difficulty)
	require.EqualError(t, err, "swipe record: cardgroupID is required")
}

func TestSwipeRecord_IsLearnedCardReview(t *testing.T) {
	t.Parallel()
	for _, phase := range []FSRSPhase{FSRSPhaseNew, FSRSPhaseLearning, FSRSPhaseReview, FSRSPhaseRelearning} {
		for _, stability := range []float64{math.Nextafter(7, 0), 7, math.NaN()} {
			r := SwipeRecord{PhaseBefore: phase, StabilityBefore: stability}
			want := phase == FSRSPhaseReview && stability == 7
			require.Equal(t, want, r.IsLearnedCardReview(), "phase %d, stability %g", phase, stability)
		}
	}
}
