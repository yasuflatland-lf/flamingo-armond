package domain

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"
)

// TestLearnWindow_Property_JSTDayBounds: Start <= now < End, End-Start == 24h,
// Start is a JST midnight and a fixed point, and NewLearnWindow wires each
// field to its helper.
func TestLearnWindow_Property_JSTDayBounds(t *testing.T) {
	t.Parallel()
	rapid.Check(t, func(t *rapid.T) {
		now := genInstant().Draw(t, "now")
		start, end := StartOfLearnDay(now), EndOfLearnDay(now)
		require.False(t, now.Before(start), "now=%v start=%v", now, start)
		require.True(t, now.Before(end), "now=%v end=%v", now, end)
		require.Equal(t, 24*time.Hour, end.Sub(start))
		local := start.In(learnDayZone)
		require.Equal(t, [4]int{0, 0, 0, 0}, [4]int{local.Hour(), local.Minute(), local.Second(), local.Nanosecond()})
		require.True(t, StartOfLearnDay(start).Equal(start))
		require.Equal(t, LearnDayKey(start), LearnDayKey(now))

		w := NewLearnWindow(now)
		require.True(t, w.Now.Equal(now))
		require.True(t, w.ReviewedBefore.Equal(start))
		require.True(t, w.DueBefore.Equal(end))
		require.True(t, w.CreditReviewedBefore.Equal(CreditReviewedBefore(now)))
	})
}

// TestCreditReviewedBefore_Property_UTCMidnightAtOrBeforeNow: the credit bound is
// the UTC midnight c with c <= now < c+24h.
func TestCreditReviewedBefore_Property_UTCMidnightAtOrBeforeNow(t *testing.T) {
	t.Parallel()
	rapid.Check(t, func(t *rapid.T) {
		now := genInstant().Draw(t, "now")
		c := CreditReviewedBefore(now)
		require.False(t, now.Before(c))
		require.True(t, now.Before(c.Add(24*time.Hour)))
		u := c.UTC()
		require.Equal(t, [4]int{0, 0, 0, 0}, [4]int{u.Hour(), u.Minute(), u.Second(), u.Nanosecond()})
	})
}

// TestEarnsSchedulingCredit_Property_AgreesWithBounds: for lastReview <= now,
// credit == lastReview < CreditReviewedBefore(now) (the serving-side SQL bound),
// ReviewedWithinLearnDay is the complement of last_review < StartOfLearnDay(now),
// and credit is monotone in now.
func TestEarnsSchedulingCredit_Property_AgreesWithBounds(t *testing.T) {
	t.Parallel()
	rapid.Check(t, func(t *rapid.T) {
		now := genInstant().Draw(t, "now")
		back := rapid.Int64Range(0, int64(72*time.Hour)).Draw(t, "back")
		last := now.Add(-time.Duration(back))
		if rapid.Bool().Draw(t, "atBoundary") {
			last = rapid.SampledFrom([]time.Time{StartOfLearnDay(now), CreditReviewedBefore(now)}).Draw(t, "boundary")
		}
		require.Equal(t, last.Before(CreditReviewedBefore(now)), EarnsSchedulingCredit(last, now),
			"last=%v now=%v", last, now)
		require.Equal(t, !last.Before(StartOfLearnDay(now)), ReviewedWithinLearnDay(last, now))

		later := now.Add(time.Duration(rapid.Int64Range(0, int64(48*time.Hour)).Draw(t, "fwd")))
		if EarnsSchedulingCredit(last, now) {
			require.True(t, EarnsSchedulingCredit(last, later))
		}
		// Backward steps and a zero lastReview never earn credit.
		require.False(t, EarnsSchedulingCredit(now, last.Add(-time.Nanosecond)))
		require.False(t, EarnsSchedulingCredit(time.Time{}, now))
	})
}

// TestDueBeforeEndOfLearnDay_Property_SameOrEarlierLearnDay checks that a card is due exactly when its learn day is today or earlier.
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

// TestLearnWindow_Property_PracticeComplementsReviewGuards checks that practice complements review eligibility and agrees with the swipe replay guard.
func TestLearnWindow_Property_PracticeComplementsReviewGuards(t *testing.T) {
	t.Parallel()
	rapid.Check(t, func(t *rapid.T) {
		now := genInstant().Draw(t, "now")
		var last time.Time
		if rapid.Bool().Draw(t, "atBoundary") {
			start, credit := StartOfLearnDay(now), CreditReviewedBefore(now)
			last = rapid.SampledFrom([]time.Time{start, credit, start.Add(-time.Nanosecond), credit.Add(-time.Nanosecond)}).Draw(t, "last")
		} else {
			back := rapid.Int64Range(0, int64(72*time.Hour)).Draw(t, "back")
			last = now.Add(-time.Duration(back))
		}
		review, practice := windowMembership(NewLearnWindow(now), last)
		require.Equal(t, !review, practice)
		require.Equal(t, ReviewedWithinLearnDay(last, now) || !EarnsSchedulingCredit(last, now), practice)
	})
}

// TestLearnWindow_Property_PracticeBoundByJSTHour checks that the practice bound is UTC midnight before 09:00 JST and JST midnight thereafter.
func TestLearnWindow_Property_PracticeBoundByJSTHour(t *testing.T) {
	t.Parallel()
	rapid.Check(t, func(t *rapid.T) {
		now := genInstant().Draw(t, "now")
		want := StartOfLearnDay(now)
		if now.In(learnDayZone).Hour() < 9 {
			want = CreditReviewedBefore(now)
		}
		require.True(t, NewLearnWindow(now).PracticeReviewedAfter().Equal(want), "now=%v want=%v", now, want)
	})
}
