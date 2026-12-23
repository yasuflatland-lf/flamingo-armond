package domain

import (
	"time"

	"github.com/rotisserie/eris"
)

type SwipeRecord struct {
	ID              string
	UserID          UserID
	CardID          string
	CardgroupID     CardgroupID
	Rating          Rating
	ReviewedAt      time.Time
	DifficultyAfter float64
	PhaseBefore     FSRSPhase
	StabilityBefore float64
	DueBefore       time.Time
}

// Metrics need the pre-swipe snapshot to distinguish Learning->Easy graduation from reviews of already-learned cards.
func NewSwipeRecord(userID UserID, cardID string, cardgroupID CardgroupID, rating Rating, reviewedAt time.Time, stateBefore FSRSState, difficultyAfter float64) (*SwipeRecord, error) {
	if cardgroupID == "" {
		return nil, eris.New("swipe record: cardgroupID is required")
	}
	id, err := NewID()
	if err != nil {
		return nil, eris.Wrap(err, "swipe record: new id")
	}
	return &SwipeRecord{
		ID:              id,
		UserID:          userID,
		CardID:          cardID,
		CardgroupID:     cardgroupID,
		Rating:          rating,
		ReviewedAt:      reviewedAt,
		DifficultyAfter: difficultyAfter,
		PhaseBefore:     stateBefore.Phase,
		StabilityBefore: stateBefore.Stability,
		DueBefore:       stateBefore.Due,
	}, nil
}

// Require the Review phase to exclude first reviews with placeholder stability.
func (r SwipeRecord) IsLearnedCardReview() bool {
	return r.PhaseBefore == FSRSPhaseReview && IsLearned(r.StabilityBefore)
}
