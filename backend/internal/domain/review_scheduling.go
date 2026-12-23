package domain

import "time"

const (
	MaxReviewIntervalDays = 180
	AgainIntervalDays     = 1
)

type FSRSGrade int

const (
	FSRSGradeAgain FSRSGrade = 1
	FSRSGradeHard  FSRSGrade = 2
	FSRSGradeGood  FSRSGrade = 3
)

func FSRSGradeFor(r Rating) FSRSGrade {
	switch r {
	case RatingAgain:
		return FSRSGradeAgain
	case RatingHard:
		return FSRSGradeHard
	case RatingGood, RatingEasy:
		return FSRSGradeGood
	default:
		panic("domain: invalid review rating")
	}
}

func RescheduleAfterAgain(next FSRSState, r Rating, reviewedAt time.Time) FSRSState {
	if r == RatingAgain {
		next.ScheduledDays = AgainIntervalDays
		next.Due = reviewedAt.Add(AgainIntervalDays * 24 * time.Hour)
	}
	return next
}
