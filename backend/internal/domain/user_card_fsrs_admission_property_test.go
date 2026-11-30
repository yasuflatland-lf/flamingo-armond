package domain

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"
)

func TestUserCardFSRS_AdmitReview_Property_MatchesLearnWindow(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(t *rapid.T) {
		instant := genInstant()
		now := instant.Draw(t, "now")
		start := StartOfLearnDay(now)
		creditCutoff := CreditReviewedBefore(now)
		end := EndOfLearnDay(now)

		lastReview := rapid.OneOf(instant, rapid.SampledFrom([]time.Time{
			start.Add(-time.Microsecond), start, creditCutoff.Add(-time.Microsecond), creditCutoff,
		})).Draw(t, "lastReview")
		due := rapid.OneOf(instant, rapid.SampledFrom([]time.Time{
			end.Add(-time.Microsecond), end, end.Add(time.Microsecond),
		})).Draw(t, "due")

		state := FSRSState{LastReview: lastReview, Due: due, Phase: FSRSPhaseReview}
		u := UserCardFSRS{UserID: "u1", CardID: "c1", State: state, CreatedAt: lastReview}
		before := u
		admission := u.AdmitReview(now)

		require.Contains(t, []ReviewAdmission{ReviewAccepted, ReviewIgnoredRepeat, ReviewIgnoredNotDue}, admission)
		require.Equal(t, before, u)
		repeat := ReviewedWithinLearnDay(lastReview, now) || !EarnsSchedulingCredit(lastReview, now)
		require.Equal(t, repeat, admission == ReviewIgnoredRepeat)

		// All generated last-review instants are nonzero.
		servable := lastReview.Before(start) && lastReview.Before(creditCutoff) && due.Before(end)
		require.Equal(t, servable, admission == ReviewAccepted)
	})
}
