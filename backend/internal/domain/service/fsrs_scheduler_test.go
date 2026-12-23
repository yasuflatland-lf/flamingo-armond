package service

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"backend/internal/domain"
)

func TestFSRSSchedulerApplyIsPure(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 4, 26, 0, 0, 0, 0, time.UTC)
	initial := domain.NewFSRSStateForNewCard(now.Add(-24 * time.Hour))
	before := initial

	got := NewFSRSScheduler().Apply(initial, domain.RatingEasy, now)

	require.Equal(t, before, initial)
	require.NotEqual(t, initial, got)
	require.Equal(t, now, got.LastReview)
}

func TestFSRSScheduler_Apply_InvalidPhasePanics(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 4, 26, 0, 0, 0, 0, time.UTC)
	scheduler := NewFSRSScheduler()

	for _, phase := range []domain.FSRSPhase{-1, 4, 99} {
		state := domain.NewFSRSStateForNewCard(now.Add(-24 * time.Hour))
		state.Phase = phase

		require.Panics(t, func() {
			scheduler.Apply(state, domain.RatingGood, now)
		}, "an unrecognised FSRSPhase must fail loudly, not schedule from a zero-valued result")
	}

	for _, phase := range []domain.FSRSPhase{
		domain.FSRSPhaseNew,
		domain.FSRSPhaseLearning,
		domain.FSRSPhaseReview,
		domain.FSRSPhaseRelearning,
	} {
		state := domain.NewFSRSStateForNewCard(now.Add(-24 * time.Hour))
		state.Phase = phase

		require.NotPanics(t, func() {
			scheduler.Apply(state, domain.RatingGood, now)
		})
	}
}

// The explicit grade guard keeps failures attributable to the caller's grade because v4 also rejects invalid ratings.
func TestFSRSScheduler_Apply_InvalidRatingPanics(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 4, 26, 0, 0, 0, 0, time.UTC)
	scheduler := NewFSRSScheduler()

	for _, rating := range []domain.Rating{0, 5} {
		state := domain.NewFSRSStateForNewCard(now.Add(-24 * time.Hour))

		require.Panics(t, func() {
			scheduler.Apply(state, rating, now)
		}, "an out-of-range Rating must fail loudly before reaching the scheduler library")
	}

	for _, rating := range []domain.Rating{
		domain.RatingAgain,
		domain.RatingHard,
		domain.RatingGood,
		domain.RatingEasy,
	} {
		state := domain.NewFSRSStateForNewCard(now.Add(-24 * time.Hour))

		require.NotPanics(t, func() {
			scheduler.Apply(state, rating, now)
		})
	}
}

// In-process callers can bypass repository validation, and swallowing the library error would persist a zero-valued SchedulingInfo.
func TestFSRSScheduler_Apply_StabilityBelowLibraryMinimumPanics(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 4, 26, 0, 0, 0, 0, time.UTC)
	scheduler := NewFSRSScheduler()

	state := domain.FSRSState{
		Due:        now,
		Stability:  0.0009,
		Difficulty: domain.MinDifficulty,
		Phase:      domain.FSRSPhaseReview,
		LastReview: now.Add(-48 * time.Hour),
	}
	require.False(t, domain.IsValidStability(state.Stability),
		"the fixture must be a stability the repository read guard now rejects, which is what makes Apply's own guard the last line of defence")

	require.Panics(t, func() {
		scheduler.Apply(state, domain.RatingGood, now)
	}, "a stability the library rejects must fail loudly, not schedule from a zero-valued result")

	// The library's stability floor is 0.001.
	state.Stability = 0.001
	require.NotPanics(t, func() {
		scheduler.Apply(state, domain.RatingGood, now)
	})
}

func TestFSRSSchedulerApplyGoldenTransitions(t *testing.T) {
	t.Parallel()

	reviewAt := time.Date(2026, 4, 26, 0, 0, 0, 0, time.UTC)
	base := domain.FSRSState{
		Due:           reviewAt.Add(-24 * time.Hour),
		Stability:     2.5,
		Difficulty:    5.0,
		ScheduledDays: 1,
		Reps:          1,
		Lapses:        0,
		LastReview:    reviewAt.Add(-24 * time.Hour),
	}

	cases := []struct {
		name          string
		state         domain.FSRSPhase
		rating        domain.Rating
		dueHours      float64
		stability     float64
		difficulty    float64
		scheduledDays int
		reps          int
		lapses        int
		outState      domain.FSRSPhase
	}{
		// Long-term scheduling skips sub-day learning steps, making learning/review/relearning rows identical for each rating.
		{"new_again", domain.FSRSPhaseNew, domain.RatingAgain, 24, 0.212000000000, 6.413300000000, 1, 2, 0, domain.FSRSPhaseReview},
		{"new_hard", domain.FSRSPhaseNew, domain.RatingHard, 48, 1.293100000000, 5.112170705601, 2, 2, 0, domain.FSRSPhaseReview},
		{"new_good", domain.FSRSPhaseNew, domain.RatingGood, 72, 2.306500000000, 2.118103970459, 3, 2, 0, domain.FSRSPhaseReview},
		{"new_easy", domain.FSRSPhaseNew, domain.RatingEasy, 72, 2.306500000000, 2.118103970459, 3, 2, 0, domain.FSRSPhaseReview},
		{"learning_again", domain.FSRSPhaseLearning, domain.RatingAgain, 24, 0.569000576174, 8.341762369297, 1, 2, 1, domain.FSRSPhaseReview},
		{"learning_hard", domain.FSRSPhaseLearning, domain.RatingHard, 120, 4.533552294443, 6.665995369297, 5, 2, 0, domain.FSRSPhaseReview},
		{"learning_good", domain.FSRSPhaseLearning, domain.RatingGood, 144, 5.881363974797, 4.990228369297, 6, 2, 0, domain.FSRSPhaseReview},
		{"learning_easy", domain.FSRSPhaseLearning, domain.RatingEasy, 144, 5.881363974797, 4.990228369297, 6, 2, 0, domain.FSRSPhaseReview},
		{"review_again", domain.FSRSPhaseReview, domain.RatingAgain, 24, 0.569000576174, 8.341762369297, 1, 2, 1, domain.FSRSPhaseReview},
		{"review_hard", domain.FSRSPhaseReview, domain.RatingHard, 120, 4.533552294443, 6.665995369297, 5, 2, 0, domain.FSRSPhaseReview},
		{"review_good", domain.FSRSPhaseReview, domain.RatingGood, 144, 5.881363974797, 4.990228369297, 6, 2, 0, domain.FSRSPhaseReview},
		{"review_easy", domain.FSRSPhaseReview, domain.RatingEasy, 144, 5.881363974797, 4.990228369297, 6, 2, 0, domain.FSRSPhaseReview},
		{"relearning_again", domain.FSRSPhaseRelearning, domain.RatingAgain, 24, 0.569000576174, 8.341762369297, 1, 2, 1, domain.FSRSPhaseReview},
		{"relearning_hard", domain.FSRSPhaseRelearning, domain.RatingHard, 120, 4.533552294443, 6.665995369297, 5, 2, 0, domain.FSRSPhaseReview},
		{"relearning_good", domain.FSRSPhaseRelearning, domain.RatingGood, 144, 5.881363974797, 4.990228369297, 6, 2, 0, domain.FSRSPhaseReview},
		{"relearning_easy", domain.FSRSPhaseRelearning, domain.RatingEasy, 144, 5.881363974797, 4.990228369297, 6, 2, 0, domain.FSRSPhaseReview},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			scheduler := NewFSRSScheduler()
			input := base
			input.Phase = tc.state

			got := scheduler.Apply(input, tc.rating, reviewAt)

			require.Equal(t, reviewAt, got.LastReview)
			require.InDelta(t, tc.dueHours, got.Due.Sub(reviewAt).Hours(), 0.001)
			require.InDelta(t, tc.stability, got.Stability, 0.000000001)
			require.InDelta(t, tc.difficulty, got.Difficulty, 0.000000001)
			require.Equal(t, tc.scheduledDays, got.ScheduledDays)
			require.Equal(t, tc.reps, got.Reps)
			require.Equal(t, tc.lapses, got.Lapses)
			require.Equal(t, tc.outState, got.Phase)
		})
	}
}

func TestNewFSRSScheduler_KeepsLongTermMode(t *testing.T) {
	t.Parallel()

	algo := NewFSRSScheduler().algo

	// RequestRetention = 0, MaximumInterval = 0 or 73000, and NaN weights trigger silent fallback.
	require.False(t, algo.EnableShortTerm)
	require.Equal(t, 0.9, algo.RequestRetention)
	require.Equal(t, float64(domain.MaxReviewIntervalDays), algo.MaximumInterval)
	require.Nil(t, algo.LearningSteps)
	require.Nil(t, algo.RelearningSteps)
}

func TestFSRSScheduler_ConsecutiveEasyAtDueTime(t *testing.T) {
	t.Parallel()
	scheduler := NewFSRSScheduler()
	state := domain.NewFSRSStateForNewCard(time.Date(2026, 4, 26, 0, 0, 0, 0, time.UTC))
	for i, days := range []int{3, 14, 57, 180, 180, 180} {
		now := state.Due
		state = scheduler.Apply(state, domain.RatingEasy, now)
		require.Equal(t, days, state.ScheduledDays, "review %d", i+1)
		require.Equal(t, now.Add(time.Duration(days)*24*time.Hour), state.Due)
		switch i + 1 {
		case 1:
			require.Less(t, state.Stability, domain.LearnedStabilityDays)
		case 2:
			require.GreaterOrEqual(t, state.Stability, domain.LearnedStabilityDays)
		case 3:
			require.GreaterOrEqual(t, state.Stability, domain.MatureStabilityDays)
		}
	}
}

func TestFSRSScheduler_AgainIsDueNextDayAfterLongStability(t *testing.T) {
	t.Parallel()
	scheduler := NewFSRSScheduler()
	state := domain.NewFSRSStateForNewCard(time.Date(2026, 4, 26, 0, 0, 0, 0, time.UTC))
	for range 4 {
		state = scheduler.Apply(state, domain.RatingEasy, state.Due)
	}
	require.GreaterOrEqual(t, state.Stability, 190.0)

	now := state.Due
	next := scheduler.Apply(state, domain.RatingAgain, now)
	require.Equal(t, 1, next.ScheduledDays)
	require.Equal(t, now.Add(24*time.Hour), next.Due)
	require.Equal(t, 1, next.Lapses)
	require.Less(t, next.Stability, state.Stability)
}
