package domain

import "time"

type UserCardFSRS struct {
	UserID    UserID
	CardID    string
	State     FSRSState
	CreatedAt time.Time
}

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

func UserCardFSRSOrNew(ucs *UserCardFSRS, userID UserID, cardID string, createdAt time.Time) *UserCardFSRS {
	if ucs != nil {
		return ucs
	}
	return NewUserCardFSRSForNewCard(userID, cardID, createdAt)
}

type ReviewAdmission uint8

const (
	ReviewAccepted ReviewAdmission = iota + 1
	ReviewIgnoredRepeat
	ReviewIgnoredNotDue
)

func (u *UserCardFSRS) AdmitReview(now time.Time) ReviewAdmission {
	if ReviewedWithinLearnDay(u.State.LastReview, now) {
		return ReviewIgnoredRepeat
	}
	if !DueBeforeEndOfLearnDay(u.State.Due, now) {
		return ReviewIgnoredNotDue
	}
	return ReviewAccepted
}

func (u *UserCardFSRS) ApplyRating(scheduler FSRSScheduler, rating Rating, now time.Time) {
	u.State = scheduler.Apply(u.State, rating, now)
}
