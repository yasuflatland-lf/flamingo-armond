package domain

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"
)

func streakTallies(now time.Time, daysAgo ...int) []ReviewTally {
	tallies := make([]ReviewTally, len(daysAgo))
	for i, n := range daysAgo {
		tallies[i] = ReviewTally{LearnDay: LearnDayKey(StartOfLearnDay(now).AddDate(0, 0, -n)), Count: 1}
	}
	return tallies
}

func TestStudyStreakFromTallies(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	previous100 := make([]int, 100)
	for i := range previous100 {
		previous100[i] = i + 1
	}
	for _, tc := range []struct {
		name    string
		daysAgo []int
		want    StudyStreak
	}{
		{"no reviews", nil, StudyStreak{}},
		{"today", []int{0}, StudyStreak{Days: 1}},
		{"today and yesterday", []int{0, 1}, StudyStreak{Days: 2}},
		{"gap yesterday", []int{0, 2}, StudyStreak{Days: 1}},
		{"yesterday", []int{1}, StudyStreak{Days: 1, ThroughPreviousDay: true}},
		{"previous hundred days", previous100, StudyStreak{Days: 100, ThroughPreviousDay: true}},
		{"missed yesterday", []int{2}, StudyStreak{}},
		{"duplicate rows", []int{1, 0, 1, 0}, StudyStreak{Days: 2}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.want, StudyStreakFromTallies(streakTallies(now, tc.daysAgo...), now))
		})
	}
}

func TestStudyStreakFromTallies_Property_FirstReviewOfTheDayAddsOne(t *testing.T) {
	t.Parallel()
	rapid.Check(t, func(t *rapid.T) {
		now := genInstant().Draw(t, "now")
		daysAgo := rapid.SliceOf(rapid.IntRange(1, 365)).Draw(t, "daysAgo")
		before := StudyStreakFromTallies(streakTallies(now, daysAgo...), now)
		after := StudyStreakFromTallies(streakTallies(now, append(daysAgo, 0)...), now)
		require.Equal(t, StudyStreak{Days: before.Days + 1}, after)
	})
}

func TestStudyStreak_CappedAt(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	daysAgo := make([]int, 366)
	for i := range daysAgo {
		daysAgo[i] = i
	}
	streak := StudyStreakFromTallies(streakTallies(now, daysAgo...), now)
	require.Equal(t, StudyStreak{Days: 366}, streak)
	require.Equal(t, StudyStreak{Days: 365}, streak.CappedAt(365))
	previous := StudyStreak{Days: 10, ThroughPreviousDay: true}
	require.Equal(t, previous, previous.CappedAt(365))
}
