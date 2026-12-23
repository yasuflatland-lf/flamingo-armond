package domain

import "time"

func StartOfLearnDay(now time.Time) time.Time {
	y, m, d := now.UTC().Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

func EndOfLearnDay(now time.Time) time.Time {
	return StartOfLearnDay(now).Add(24 * time.Hour)
}

func LearnDayKey(t time.Time) string { return StartOfLearnDay(t).Format(time.DateOnly) }

type LearnWindow struct {
	Now            time.Time
	ReviewedBefore time.Time
	DueBefore      time.Time
}

func NewLearnWindow(now time.Time) LearnWindow {
	return LearnWindow{
		Now:            now,
		ReviewedBefore: StartOfLearnDay(now),
		DueBefore:      EndOfLearnDay(now),
	}
}

func (w LearnWindow) PracticeReviewedAfter() time.Time {
	return w.ReviewedBefore
}

func ReviewedWithinLearnDay(lastReview, now time.Time) bool {
	return !lastReview.Before(StartOfLearnDay(now))
}

func DueBeforeEndOfLearnDay(due, now time.Time) bool {
	return due.Before(EndOfLearnDay(now))
}
