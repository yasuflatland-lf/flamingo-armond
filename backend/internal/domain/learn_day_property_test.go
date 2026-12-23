package domain

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"
)

func TestLearnWindow_Property_UTCDayBounds(t *testing.T) {
	t.Parallel()
	rapid.Check(t, func(t *rapid.T) {
		now := genInstant().Draw(t, "now")
		start, end := StartOfLearnDay(now), EndOfLearnDay(now)
		require.False(t, now.Before(start), "now=%v start=%v", now, start)
		require.True(t, now.Before(end), "now=%v end=%v", now, end)
		require.Equal(t, 24*time.Hour, end.Sub(start))
		require.Equal(t, time.UTC, start.Location())
		require.Equal(t, [4]int{0, 0, 0, 0}, [4]int{start.Hour(), start.Minute(), start.Second(), start.Nanosecond()})
		require.True(t, StartOfLearnDay(start).Equal(start))
		require.Equal(t, now.UTC().Format(time.DateOnly), LearnDayKey(now))

		w := NewLearnWindow(now)
		require.True(t, w.Now.Equal(now))
		require.True(t, w.ReviewedBefore.Equal(start))
		require.True(t, w.DueBefore.Equal(end))
		require.Equal(t, start, w.PracticeReviewedAfter())
	})
}

func TestReviewedWithinLearnDay_Property_AgreesWithDayStart(t *testing.T) {
	t.Parallel()
	rapid.Check(t, func(t *rapid.T) {
		now := genInstant().Draw(t, "now")
		last := genInstant().Draw(t, "last")
		require.Equal(t, !last.Before(StartOfLearnDay(now)), ReviewedWithinLearnDay(last, now))
	})
}

func TestDueBeforeEndOfLearnDay_Property_SameOrEarlierLearnDay(t *testing.T) {
	t.Parallel()
	rapid.Check(t, func(t *rapid.T) {
		now := genInstant().Draw(t, "now")
		var due time.Time
		if rapid.Bool().Draw(t, "atBoundary") {
			end := EndOfLearnDay(now)
			due = rapid.SampledFrom([]time.Time{end, end.Add(-time.Nanosecond)}).Draw(t, "due")
		} else {
			due = genInstant().Draw(t, "due")
		}
		require.Equal(t, LearnDayKey(due) <= LearnDayKey(now), DueBeforeEndOfLearnDay(due, now))
	})
}

func TestLearnWindow_Property_PracticeComplementsReviewGuards(t *testing.T) {
	t.Parallel()
	rapid.Check(t, func(t *rapid.T) {
		now := genInstant().Draw(t, "now")
		start := StartOfLearnDay(now)
		last := rapid.OneOf(genInstant(), rapid.SampledFrom([]time.Time{start, start.Add(-time.Nanosecond), time.Time{}})).Draw(t, "last")
		review, practice := windowMembership(NewLearnWindow(now), last)
		require.NotEqual(t, review, practice)
		require.Equal(t, ReviewedWithinLearnDay(last, now), practice)
	})
}
