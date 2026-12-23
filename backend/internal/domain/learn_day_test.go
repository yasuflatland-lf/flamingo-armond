package domain

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func windowMembership(w LearnWindow, lastReview time.Time) (reviewEligible, practice bool) {
	reviewEligible = lastReview.Before(w.ReviewedBefore)
	practice = !lastReview.Before(w.PracticeReviewedAfter())
	return reviewEligible, practice
}

func TestLearnDay_BoundaryExamples(t *testing.T) {
	t.Parallel()
	midnight := time.Date(2026, 6, 5, 0, 0, 0, 0, time.UTC)
	require.Equal(t, "2026-06-04", LearnDayKey(midnight.Add(-time.Nanosecond)))
	require.Equal(t, "2026-06-05", LearnDayKey(midnight))
	require.Equal(t, "2026-06-04", LearnDayKey(time.Date(2026, 6, 5, 8, 59, 0, 0, time.FixedZone("", 9*3600))))

	last := time.Date(2026, 6, 4, 14, 30, 0, 0, time.UTC)
	due := time.Date(2026, 6, 4, 23, 0, 0, 0, time.UTC)
	card := UserCardFSRS{State: FSRSState{LastReview: last, Due: due}}
	require.Equal(t, ReviewIgnoredRepeat, card.AdmitReview(due))
	require.Equal(t, ReviewAccepted, card.AdmitReview(midnight))

	end := midnight.Add(24 * time.Hour)
	card.State.Due = end.Add(-time.Nanosecond)
	require.Equal(t, ReviewAccepted, card.AdmitReview(midnight))
	card.State.Due = end
	require.Equal(t, ReviewIgnoredNotDue, card.AdmitReview(midnight))

	card.State = FSRSState{Due: midnight}
	require.Equal(t, ReviewAccepted, card.AdmitReview(midnight))
	card.State.LastReview = midnight.Add(time.Nanosecond)
	require.Equal(t, ReviewIgnoredRepeat, card.AdmitReview(midnight))
}
