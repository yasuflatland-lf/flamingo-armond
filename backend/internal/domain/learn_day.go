package domain

import "time"

// learnDayZone is the fixed UTC+9 offset used to compute the learner's
// start-of-day boundary. JST observes no daylight saving, so a fixed offset
// is exact and avoids a tzdata dependency. The product currently assumes a
// Japan-resident learner; promote to a per-user preference if that breaks.
var learnDayZone = time.FixedZone("JST", 9*60*60)

// StartOfLearnDay returns the JST midnight at or before now. The learn queue's
// review window includes only cards whose last_review is strictly before this
// boundary, so a card swiped today never re-enters today's queue regardless of
// its FSRS re-due interval. JST observes no DST, so a fixed offset is exact.
func StartOfLearnDay(now time.Time) time.Time {
	local := now.In(learnDayZone)
	y, m, d := local.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, learnDayZone)
}

// EndOfLearnDay returns the JST midnight strictly after now — the exclusive
// upper bound of the current learn day. JST has no DST, so Add(24h) is exact.
func EndOfLearnDay(now time.Time) time.Time {
	return StartOfLearnDay(now).Add(24 * time.Hour)
}

// EarnsSchedulingCredit reports whether a review at now advances the FSRS
// schedule for a card last reviewed at lastReview. go-fsrs counts elapsed days as
// a UTC calendar-date difference, so credit is earned exactly when the two
// instants fall on different UTC dates: on the same date retrievability is 1 and
// the recall stability growth factor exp((1-r)*W10)-1 is bit-exactly 0.
//
// Wall-clock distance is not the rule and must not be substituted for it. A
// repeat one hour apart across UTC midnight earns the same stability growth as
// one 24 hours apart, while a repeat 23 hours apart inside a single UTC date
// earns none. A zero LastReview and a backward clock step both earn nothing,
// mirroring the library's own New-card and hours<0 clamps.
func EarnsSchedulingCredit(lastReview, now time.Time) bool {
	if lastReview.IsZero() || now.Before(lastReview) {
		return false
	}
	return !utcCalendarDay(lastReview).Equal(utcCalendarDay(now))
}

// utcCalendarDay truncates t to UTC midnight, the operation go-fsrs applies to
// both operands before differencing them. Constructing the date explicitly rather
// than calling Truncate(24*time.Hour) keeps the mirror obvious: Truncate happens
// to agree only because Go's zero time is itself a UTC midnight.
func utcCalendarDay(t time.Time) time.Time {
	u := t.UTC()
	y, m, d := u.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// CreditReviewedBefore returns UTC midnight of now's UTC date, the exclusive
// last_review bound for scheduling credit. EarnsSchedulingCredit uses the same
// calendar-date rule; a rolling 24-hour floor would withhold valid overnight reviews.
func CreditReviewedBefore(now time.Time) time.Time {
	return utcCalendarDay(now)
}

// LearnDayKey returns the canonical JST learn-day key (YYYY-MM-DD) for t.
func LearnDayKey(t time.Time) string { return StartOfLearnDay(t).Format(time.DateOnly) }

// LearnWindow is constructed by NewLearnWindow; test literals may override bounds.
// Now — review ORDER BY floor(extract(epoch FROM (Now - ucs.last_review)) / 86400) / stability.
// ReviewedBefore — review: ucs.last_review < ReviewedBefore (StartOfLearnDay).
// DueBefore — review: ucs.due < DueBefore (EndOfLearnDay, exclusive).
// CreditReviewedBefore — review: ucs.last_review < CreditReviewedBefore (UTC-date credit bound).
// PracticeReviewedAfter — practice: ucs.last_review >= min(ReviewedBefore, CreditReviewedBefore).
type LearnWindow struct {
	Now                  time.Time
	ReviewedBefore       time.Time
	DueBefore            time.Time
	CreditReviewedBefore time.Time
}

// NewLearnWindow derives the canonical learn-queue window from a single now.
func NewLearnWindow(now time.Time) LearnWindow {
	return LearnWindow{
		Now:                  now,
		ReviewedBefore:       StartOfLearnDay(now),
		DueBefore:            EndOfLearnDay(now),
		CreditReviewedBefore: CreditReviewedBefore(now),
	}
}

// PracticeReviewedAfter returns the inclusive last_review lower bound of the
// practice pool: the earlier of ReviewedBefore and CreditReviewedBefore. A reviewed
// card fails the review window's last_review guards exactly when its last_review is
// at or after this instant. Practice ignores due, so a reviewed card that is not yet
// due and was last reviewed before this instant is in neither window.
func (w LearnWindow) PracticeReviewedAfter() time.Time {
	if w.CreditReviewedBefore.Before(w.ReviewedBefore) {
		return w.CreditReviewedBefore
	}
	return w.ReviewedBefore
}

// ReviewedWithinLearnDay reports whether lastReview is at or after StartOfLearnDay(now).
// It complements only the serving-side `ucs.last_review < StartOfLearnDay(now)` guard;
// the complement of the whole serving last_review predicate (repository/card_due.go)
// is ReviewedWithinLearnDay(lr, now) || !EarnsSchedulingCredit(lr, now), which is how
// UserCardFSRS.AdmitReview decides whether a swipe is a repeat.
func ReviewedWithinLearnDay(lastReview, now time.Time) bool {
	return !lastReview.Before(StartOfLearnDay(now))
}

// DueBeforeEndOfLearnDay reports whether due falls before the end of the JST
// learn day containing now. It is the Go form of the serving-side SQL predicate
// `ucs.due < EndOfLearnDay(now)` in repository/card_due.go (findDueCardsOn):
// a card due exactly at the next JST midnight belongs to tomorrow on both sides.
func DueBeforeEndOfLearnDay(due, now time.Time) bool {
	return due.Before(EndOfLearnDay(now))
}
