package service

import (
	"fmt"
	"time"

	fsrs "github.com/open-spaced-repetition/go-fsrs/v4"

	"backend/internal/domain"
)

type FSRSScheduler struct{ algo *fsrs.FSRS }

// fsrs.NewFSRS silently substitutes defaults on validation failure, enabling short-term mode
// and breaking the mastery/statistics parity at domain.LearnedStabilityDays.
//
// Clearing unused learning steps removes the coupling to clipParameters, which derives the W17/W18
// ceiling from len(RelearningSteps). Both nil and the default one-element slice yield a ceiling of 2.0.
func NewFSRSScheduler() *FSRSScheduler {
	params := fsrs.DefaultParam()
	params.EnableShortTerm = false
	params.LearningSteps = nil
	params.RelearningSteps = nil
	params.MaximumInterval = domain.MaxReviewIntervalDays
	if err := params.Validate(); err != nil {
		panic(fmt.Sprintf("service: fsrs scheduler: invalid parameters: %v", err))
	}
	algo := fsrs.NewFSRS(params)
	if algo.EnableShortTerm {
		panic("service: fsrs scheduler: go-fsrs discarded EnableShortTerm = false")
	}
	return &FSRSScheduler{algo: algo}
}

// The library's phase dispatch has no default arm, so an invalid phase would silently wipe the card's state.
// Invalid ratings and phases are programmer errors. Stability underflow or an invalid library result
// has no caller-side remedy, and accepting a zero-valued scheduling result would destroy the card's state.
//
// Omitting fsrs.Card.RemainingSteps is lossless in long-term mode because setReviewState zeroes it
// and the scheduler never reads it. In short-term mode every card would restart at step 0.
func (s *FSRSScheduler) Apply(state domain.FSRSState, rating domain.Rating, now time.Time) domain.FSRSState {
	if !state.Phase.IsValid() {
		panic(fmt.Sprintf("service: fsrs scheduler: invalid FSRSPhase %d", int(state.Phase)))
	}
	if !rating.IsValid() {
		panic(fmt.Sprintf("service: fsrs scheduler: invalid Rating %d", int(rating)))
	}

	// The library rejects negative elapsed time, so NTP or cross-instance clock skew would otherwise cause a panic.
	if now.Before(state.LastReview) {
		now = state.LastReview
	}

	info, err := s.algo.Next(fsrs.Card{
		Due:           state.Due,
		Stability:     state.Stability,
		Difficulty:    state.Difficulty,
		ScheduledDays: uint64(state.ScheduledDays),
		Reps:          uint64(state.Reps),
		Lapses:        uint64(state.Lapses),
		State:         fsrs.State(state.Phase),
		LastReview:    state.LastReview,
	}, now, fsrs.Rating(domain.FSRSGradeFor(rating)))
	if err != nil {
		panic(fmt.Sprintf("service: fsrs scheduler: v4 rejected a validated input: %v", err))
	}

	result := domain.FSRSState{
		Due:           info.Card.Due,
		Stability:     info.Card.Stability,
		Difficulty:    info.Card.Difficulty,
		ScheduledDays: int(info.Card.ScheduledDays),
		Reps:          int(info.Card.Reps),
		Lapses:        int(info.Card.Lapses),
		Phase:         domain.FSRSPhase(info.Card.State),
		LastReview:    now,
	}
	return domain.RescheduleAfterAgain(result, rating, now)
}
