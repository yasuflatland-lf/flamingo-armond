package domain

import (
	"time"

	"github.com/rotisserie/eris"
)

type CardReview struct {
	Admission ReviewAdmission
	Schedule  *UserCardFSRS
	Record    *SwipeRecord
}

type ReviewInput struct {
	UserID      UserID
	CardID      CardID
	CardgroupID CardgroupID
	Rating      Rating
	Now         time.Time
}

func ReviewCard(scheduler FSRSScheduler, existing *UserCardFSRS, in ReviewInput) (CardReview, error) {
	// A new schedule starts with LastReview set to Now, so its first review bypasses admission.
	if existing != nil {
		switch admission := existing.AdmitReview(in.Now); admission {
		case ReviewAccepted:
		case ReviewIgnoredRepeat, ReviewIgnoredNotDue:
			return CardReview{Admission: admission}, nil
		default:
			return CardReview{}, eris.Errorf("card review: unknown review admission %d", admission)
		}
	}

	schedule := *UserCardFSRSOrNew(existing, in.UserID, in.CardID, in.Now)
	before := schedule.State
	schedule.ApplyRating(scheduler, in.Rating, in.Now)
	record, err := NewSwipeRecord(in.UserID, in.CardID, in.CardgroupID, in.Rating, in.Now, before, schedule.State.Difficulty)
	if err != nil {
		return CardReview{}, eris.Wrap(err, "card review: new swipe record")
	}
	return CardReview{Admission: ReviewAccepted, Schedule: &schedule, Record: record}, nil
}
