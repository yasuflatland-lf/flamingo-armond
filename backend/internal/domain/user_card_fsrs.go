package domain

import (
	"time"

	"github.com/rotisserie/eris"
)

// UserCardFSRS is the per-user scheduling aggregate for a card.
type UserCardFSRS struct {
	UserID    UserID
	CardID    string
	State     FSRSState
	CreatedAt time.Time
}

// FSRSScheduler is the consumer-defined interface for the FSRS scheduler.
// *service.FSRSScheduler satisfies it implicitly.
type FSRSScheduler interface {
	Apply(state FSRSState, rating Rating, now time.Time) FSRSState
}

func NewUserCardFSRSForNewCard(userID UserID, cardID string, now time.Time) *UserCardFSRS {
	if userID == "" || cardID == "" {
		panic("user_card_fsrs: userID and cardID must not be empty")
	}
	return &UserCardFSRS{
		UserID:    userID,
		CardID:    cardID,
		State:     NewFSRSStateForNewCard(now),
		CreatedAt: now,
	}
}

// UserCardFSRSOrNew returns ucs when a scheduling record exists and the default
// new-card state otherwise. A nil record is the DataLoader's documented
// "never seen this card" signal; keeping this reconstitution rule on the
// aggregate prevents the resolver read path and swipe write path from drifting
// on what a missing row means.
func UserCardFSRSOrNew(ucs *UserCardFSRS, userID UserID, cardID string, createdAt time.Time) *UserCardFSRS {
	if ucs != nil {
		return ucs
	}
	return NewUserCardFSRSForNewCard(userID, cardID, createdAt)
}

// ReviewAdmission is the verdict on whether a swipe on an existing scheduling row is recorded.
// Its zero value is invalid.
type ReviewAdmission uint8

const (
	ReviewAccepted ReviewAdmission = iota + 1
	ReviewIgnoredRepeat
	ReviewIgnoredNotDue
)

// AdmitReview decides whether to record a swipe on a scheduling row loaded
// from the repository. A card with no row is served by the new-card window
// and its first swipe bypasses admission. NewUserCardFSRSForNewCard sets
// LastReview to now, which would classify that first swipe as a repeat.
//
// Both repeat checks are required. Two swipes can straddle JST midnight at
// 15:00 UTC and still fall on the same UTC date, so the second earns no
// scheduling credit. They can also straddle UTC midnight within one JST learn
// day, when credit is available but the learn-day spacing rule still applies.
// For a nonzero LastReview, their union complements the two last_review
// bounds in repository/card_due.go: strictly before both StartOfLearnDay
// and CreditReviewedBefore.
//
// After checking for repeats, admission uses the review window's exclusive
// due bound, EndOfLearnDay. This allows reviews of cards due later today and
// ignores cards due at or after the next JST midnight.
func (u *UserCardFSRS) AdmitReview(now time.Time) ReviewAdmission {
	if ReviewedWithinLearnDay(u.State.LastReview, now) || !EarnsSchedulingCredit(u.State.LastReview, now) {
		return ReviewIgnoredRepeat
	}
	if !DueBeforeEndOfLearnDay(u.State.Due, now) {
		return ReviewIgnoredNotDue
	}
	return ReviewAccepted
}

// ApplyRating recomputes the scheduling state via the provided scheduler.
// An invalid rating leaves the aggregate unchanged and returns an error.
func (u *UserCardFSRS) ApplyRating(scheduler FSRSScheduler, rating Rating, now time.Time) error {
	if !rating.IsValid() {
		return eris.Errorf("user_card_fsrs: invalid rating %d", rating)
	}
	u.State = scheduler.Apply(u.State, rating, now)
	return nil
}
