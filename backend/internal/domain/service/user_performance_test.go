package service

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"backend/internal/domain"
)

func TestComputeMetrics(t *testing.T) {
	t.Parallel()

	// 03:00 UTC == 12:00 JST, safely inside one JST learn-day, so the
	// relative-day fixtures below stay on consecutive JST learn-days.
	now := time.Date(2026, 4, 30, 3, 0, 0, 0, time.UTC)

	cases := []struct {
		name   string
		swipes []domain.SwipeRecord
		want   PerformanceMetrics
	}{
		{
			// Exactly at the learned boundary the gate is inclusive, matching
			// ClassifyMastery, so the review counts.
			name: "stability at the learned boundary counts the review",
			swipes: []domain.SwipeRecord{
				swipeStability(domain.RatingGood, now, state(5, 9, domain.FSRSPhaseReview).Difficulty, domain.FSRSPhaseReview, 7.0, now),
			},
			want: PerformanceMetrics{
				SuccessRate:   1,
				AvgDifficulty: 0.5,
				RetentionRate: 1,
				StudyStreak:   1,
				LapseRate:     0,
				ReviewCount:   1,
			},
		},
		{
			// A review at 23:59 JST is on time for a due at 00:30 JST that day,
			// even across UTC dates; a day end taken from the UTC date fails here.
			name: "review at the end of the due's JST day is on time even across a UTC date change",
			swipes: []domain.SwipeRecord{
				swipeBefore(
					domain.RatingGood,
					time.Date(2026, 4, 30, 14, 59, 0, 0, time.UTC), // 4/30 23:59 JST
					state(5, 9, domain.FSRSPhaseReview).Difficulty,
					domain.FSRSPhaseReview,
					time.Date(2026, 4, 29, 15, 30, 0, 0, time.UTC), // 4/30 00:30 JST
				),
			},
			want: PerformanceMetrics{
				SuccessRate:   1,
				AvgDifficulty: 0.5,
				RetentionRate: 1,
				StudyStreak:   1,
				LapseRate:     0,
				ReviewCount:   1,
			},
		},
		{
			// An inclusive day end (!After) would call this on time.
			name: "review exactly at the JST midnight ending the due's day is late",
			swipes: []domain.SwipeRecord{
				swipeBefore(
					domain.RatingGood,
					time.Date(2026, 4, 29, 15, 0, 0, 0, time.UTC), // 4/30 00:00:00 JST
					state(5, 9, domain.FSRSPhaseReview).Difficulty,
					domain.FSRSPhaseReview,
					time.Date(2026, 4, 29, 11, 0, 0, 0, time.UTC), // 4/29 20:00 JST
				),
			},
			want: PerformanceMetrics{
				SuccessRate:   1,
				AvgDifficulty: 0.5,
				RetentionRate: 0,
				StudyStreak:   1,
				LapseRate:     0,
				ReviewCount:   1,
			},
		},
		{
			// One microsecond, the stored timestamptz precision, before the
			// strict day end; an end pulled earlier would call this late.
			name: "review one microsecond before the JST midnight ending the due's day is on time",
			swipes: []domain.SwipeRecord{
				swipeBefore(
					domain.RatingGood,
					time.Date(2026, 4, 29, 14, 59, 59, 999999000, time.UTC), // 4/29 23:59:59.999999 JST
					state(5, 9, domain.FSRSPhaseReview).Difficulty,
					domain.FSRSPhaseReview,
					time.Date(2026, 4, 29, 11, 0, 0, 0, time.UTC), // 4/29 20:00 JST
				),
			},
			want: PerformanceMetrics{
				SuccessRate:   1,
				AvgDifficulty: 0.5,
				RetentionRate: 1,
				StudyStreak:   0,
				LapseRate:     0,
				ReviewCount:   1,
			},
		},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := ComputeMetrics(tc.swipes, now)

			require.InDelta(t, tc.want.SuccessRate, got.SuccessRate, 0.000000001)
			require.InDelta(t, tc.want.AvgDifficulty, got.AvgDifficulty, 0.000000001)
			require.InDelta(t, tc.want.RetentionRate, got.RetentionRate, 0.000000001)
			require.Equal(t, tc.want.StudyStreak, got.StudyStreak)
			require.InDelta(t, tc.want.LapseRate, got.LapseRate, 0.000000001)
			require.Equal(t, tc.want.ReviewCount, got.ReviewCount)
		})
	}
}

// TestComputeMetrics_KnownReviewCount pins the denominator behind RetentionRate
// and LapseRate as a separate wire field, and the two branches that leave it at
// zero: an empty window, where both rates carry the neutral 0.5 placeholder, and
// a window whose swipes all fail the known-card gate, where both rates are a
// real 0. ReviewCount distinguishes these two windows.
func TestComputeMetrics_KnownReviewCount(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 4, 30, 3, 0, 0, 0, time.UTC)

	t.Run("an empty window carries the placeholder on every rate", func(t *testing.T) {
		t.Parallel()

		got := ComputeMetrics(nil, now)

		require.InDelta(t, 0.5, got.SuccessRate, 0.000000001)
		require.InDelta(t, 0.5, got.AvgDifficulty, 0.000000001)
		require.InDelta(t, 0.5, got.RetentionRate, 0.000000001)
		require.InDelta(t, 0.5, got.LapseRate, 0.000000001)
		require.Equal(t, 0, got.ReviewCount)
		require.Equal(t, 0, got.KnownReviewCount)
	})

	t.Run("swipes without gated reviews leave the known-review count at zero", func(t *testing.T) {
		t.Parallel()

		got := ComputeMetrics([]domain.SwipeRecord{
			// New-card swipe and a Learning->Easy graduation: neither is a review
			// of an already-learned card.
			swipeBefore(domain.RatingAgain, now, state(5, 0, domain.FSRSPhaseLearning).Difficulty, domain.FSRSPhaseNew, now),
			swipeBefore(domain.RatingEasy, now, state(5, 1, domain.FSRSPhaseReview).Difficulty, domain.FSRSPhaseLearning, now),
		}, now)

		require.Equal(t, 2, got.ReviewCount)
		require.Equal(t, 0, got.KnownReviewCount)
		require.Zero(t, got.RetentionRate)
		require.Zero(t, got.LapseRate)
	})
}

func TestIsKnownCardReview(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		swipe domain.SwipeRecord
		want  bool
	}{
		{
			name: "review below the learned boundary is excluded",
			swipe: domain.SwipeRecord{
				PhaseBefore:     domain.FSRSPhaseReview,
				StabilityBefore: domain.LearnedStabilityDays - 0.1,
			},
			want: false,
		},
		{
			name: "review at the learned boundary is included",
			swipe: domain.SwipeRecord{
				PhaseBefore:     domain.FSRSPhaseReview,
				StabilityBefore: domain.LearnedStabilityDays,
			},
			want: true,
		},
		{
			name: "new phase is excluded with learned-band stability",
			swipe: domain.SwipeRecord{
				PhaseBefore:     domain.FSRSPhaseNew,
				StabilityBefore: domain.LearnedStabilityDays,
			},
			want: false,
		},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			require.Equal(t, tc.want, isKnownCardReview(tc.swipe))
		})
	}
}

func TestComputeWindowedMetrics(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 7, 18, 3, 0, 0, 0, time.UTC)
	reviewState := state(5, 1, domain.FSRSPhaseReview)

	t.Run("includes exact cutoff boundaries", func(t *testing.T) {
		t.Parallel()

		swipes := []domain.SwipeRecord{
			swipe(domain.RatingGood, now, reviewState.Difficulty),
			swipe(domain.RatingGood, now.AddDate(0, 0, -7), reviewState.Difficulty),
			swipe(domain.RatingGood, now.AddDate(0, 0, -7).Add(-time.Nanosecond), reviewState.Difficulty),
			swipe(domain.RatingGood, now.AddDate(0, 0, -30), reviewState.Difficulty),
			swipe(domain.RatingGood, now.AddDate(0, 0, -30).Add(-time.Nanosecond), reviewState.Difficulty),
		}

		got := ComputeWindowedMetrics(swipes, now)

		require.Equal(t, 5, got.Days365.ReviewCount)
		require.Equal(t, 4, got.Days30.ReviewCount)
		require.Equal(t, 2, got.Days7.ReviewCount)
	})
}

// TestComputeMetrics_JSTLearnDayBoundary proves the study streak and distinct-day
// counting bucket on the canonical JST learn-day, not on UTC. A swipe at 00:30 JST
// (= the previous day 15:30 UTC) must count on its JST calendar day, and a streak
// spanning that boundary must stay unbroken. Under UTC bucketing the same fixtures
// would yield a streak of 0.
func TestComputeMetrics_JSTLearnDayBoundary(t *testing.T) {
	t.Parallel()

	// now is 2026-05-02 10:00 JST (= 2026-05-02 01:00 UTC); the current learn-day is 2026-05-02.
	now := time.Date(2026, 5, 2, 1, 0, 0, 0, time.UTC)

	swipes := []domain.SwipeRecord{
		// 2026-05-02 00:30 JST: counts on 2026-05-02, not the previous UTC day.
		swipe(domain.RatingEasy, time.Date(2026, 5, 1, 15, 30, 0, 0, time.UTC), state(5, 1, domain.FSRSPhaseReview).Difficulty),
		// 2026-05-01 00:30 JST: the previous learn-day.
		swipe(domain.RatingEasy, time.Date(2026, 4, 30, 15, 30, 0, 0, time.UTC), state(5, 1, domain.FSRSPhaseReview).Difficulty),
	}

	got := ComputeMetrics(swipes, now)

	require.Equal(t, 2, got.StudyStreak)
}

// TestStudyStreak_ReturnsUnclampedRunLength pins the raw streak behaviour the
// stats usecase's cap exists for: given 366 consecutive JST learn-day keys
// ending at the current learn-day, the walk reports the full run length of 366.
// studyStreak applies no cap of its own — it stops only at the first missing
// day — so a run one longer than the reported 365-day maximum reaches the
// caller intact. That the inclusive [now-365d, now] fetch window can actually
// supply 366 learn-days is proven end to end by
// TestStatsUsecase_MyLearningStats_StreakCappedAtStatsWindowDays in
// backend/internal/usecase/stats_test.go, which seeds swipes across the
// inclusive cutoff and asserts every reported window clamps back to 365.
func TestStudyStreak_ReturnsUnclampedRunLength(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 7, 18, 3, 0, 0, 0, time.UTC)
	daysSeen := make(map[string]struct{}, 366)
	for day := domain.StartOfLearnDay(now); len(daysSeen) < 366; day = day.AddDate(0, 0, -1) {
		daysSeen[domain.LearnDayKey(day)] = struct{}{}
	}

	require.Equal(t, 366, studyStreak(daysSeen, now))
}

// TestNormalizedDifficulty pins the FSRS floor regression: a difficulty of
// exactly 1.0 must normalize to 0.1, not 1.0 — a strict `> 1` guard would skip
// the division at the floor and report mastered cards as maximally difficult.
// The clamp(d/10, 0, 1) law is TestNormalizedDifficulty_Property_ClampedTenth.
func TestNormalizedDifficulty(t *testing.T) {
	t.Parallel()
	require.InDelta(t, 0.1, normalizedDifficulty(1.0), 1e-9)
}

// swipe builds an on-time review with a learned-band pre-swipe snapshot.
func swipe(rating domain.Rating, reviewedAt time.Time, difficultyAfter float64) domain.SwipeRecord {
	return domain.SwipeRecord{
		Rating:          rating,
		ReviewedAt:      reviewedAt,
		DifficultyAfter: difficultyAfter,
		PhaseBefore:     domain.FSRSPhaseReview,
		StabilityBefore: domain.LearnedStabilityDays,
		DueBefore:       reviewedAt,
	}
}

// swipeStability builds a swipe record carrying the full pre-swipe snapshot,
// including the stability and due instant the card held before the rating was
// applied.
func swipeStability(
	rating domain.Rating,
	reviewedAt time.Time,
	difficultyAfter float64,
	phaseBefore domain.FSRSPhase,
	stabilityBefore float64,
	dueBefore time.Time,
) domain.SwipeRecord {
	sr := swipeBefore(rating, reviewedAt, difficultyAfter, phaseBefore, dueBefore)
	sr.StabilityBefore = stabilityBefore
	return sr
}

// swipeBefore builds a swipe record carrying the pre-swipe phase, learned-band
// stability, and due instant that the metrics layer reads independently of the
// post-swipe difficulty.
func swipeBefore(
	rating domain.Rating,
	reviewedAt time.Time,
	difficultyAfter float64,
	phaseBefore domain.FSRSPhase,
	dueBefore time.Time,
) domain.SwipeRecord {
	return domain.SwipeRecord{
		Rating:          rating,
		ReviewedAt:      reviewedAt,
		DifficultyAfter: difficultyAfter,
		PhaseBefore:     phaseBefore,
		StabilityBefore: domain.LearnedStabilityDays,
		DueBefore:       dueBefore,
	}
}

func state(difficulty float64, scheduledDays int, cardState domain.FSRSPhase) domain.FSRSState {
	return domain.FSRSState{
		Difficulty:    difficulty,
		ScheduledDays: scheduledDays,
		Phase:         cardState,
	}
}
