package usecase

import (
	"context"

	"github.com/rotisserie/eris"

	"backend/internal/auth"
	"backend/internal/domain"
	"backend/internal/domain/service"
)

const (
	strugglingCardsLimit = 10
	// Calendar days keep streaks independent of swipe volume.
	statsWindowDays = 365
)

type StatsUsecase interface {
	MyLearningStats(ctx context.Context) (*LearningStatsResult, error)
}

type statsFSRSRepo interface {
	TallyMasteryByUser(ctx context.Context, userID string) ([]domain.MasteryTally, error)
	ListStrugglingCards(ctx context.Context, userID string, limit int) ([]domain.StrugglingCard, error)
	CountCardsByCardgroupForUser(ctx context.Context, userID string) (map[domain.CardgroupID]int, error)
}

type statsSwipeRepo interface {
	TallyReviewsByUser(ctx context.Context, userID string, window domain.ReviewTallyWindow) ([]domain.ReviewTally, error)
}

type statsUsecase struct {
	fsrsRepo  statsFSRSRepo
	swipeRepo statsSwipeRepo
	clock     Clock
}

func NewStats(fsrsRepo statsFSRSRepo, swipeRepo statsSwipeRepo, clock Clock) StatsUsecase {
	if clock == nil {
		clock = systemClock{}
	}
	return &statsUsecase{fsrsRepo: fsrsRepo, swipeRepo: swipeRepo, clock: clock}
}

type LearningStatsResult struct {
	Mastery service.MasteryBreakdown
	Decks   []service.DeckMastery
	// Decks omits empty decks, so clients cannot distinguish an empty deck from no decks using that list alone.
	OwnsAnyDeck     bool
	Windows         service.WindowedMetrics
	StrugglingCards []domain.StrugglingCard
}

func (u *statsUsecase) MyLearningStats(ctx context.Context) (*LearningStatsResult, error) {
	caller := auth.UserFrom(ctx)
	if err := requireCallerSub(caller); err != nil {
		return nil, err // Keep ucerr.ErrUnauthenticated unwrapped.
	}

	now := u.clock.Now().UTC()
	// UTC keeps calendar arithmetic aligned with reviewed_at regardless of the server time zone.
	window := service.NewReviewTallyWindow(now, statsWindowDays)
	var masteryTallies []domain.MasteryTally
	var struggling []domain.StrugglingCard
	var totals map[domain.CardgroupID]int
	var tallies []domain.ReviewTally
	err := runConcurrently(ctx,
		func(ctx context.Context) error {
			var err error
			masteryTallies, err = u.fsrsRepo.TallyMasteryByUser(ctx, caller.Sub)
			return wrapInfraErr(err, "usecase: stats: tally mastery")
		},
		func(ctx context.Context) error {
			var err error
			struggling, err = u.fsrsRepo.ListStrugglingCards(ctx, caller.Sub, strugglingCardsLimit)
			return wrapInfraErr(err, "usecase: stats: list struggling cards")
		},
		func(ctx context.Context) error {
			var err error
			totals, err = u.fsrsRepo.CountCardsByCardgroupForUser(ctx, caller.Sub)
			return wrapInfraErr(err, "usecase: stats: count cards by cardgroup")
		},
		func(ctx context.Context) error {
			var err error
			tallies, err = u.swipeRepo.TallyReviewsByUser(ctx, caller.Sub, window)
			return wrapInfraErr(err, "usecase: stats: tally reviews")
		},
	)
	if err != nil {
		return nil, err
	}

	mastery, decks, err := service.AggregateMastery(masteryTallies, totals)
	if err != nil {
		return nil, eris.Wrap(err, "usecase: stats: aggregate mastery")
	}

	windows := service.ComputeWindowedMetrics(tallies, now)
	windows.Days365 = capStreak(windows.Days365)
	windows.Days30 = capStreak(windows.Days30)
	windows.Days7 = capStreak(windows.Days7)

	if struggling == nil {
		struggling = []domain.StrugglingCard{}
	}
	return &LearningStatsResult{
		Mastery:         mastery,
		Decks:           decks,
		OwnsAnyDeck:     len(totals) > 0,
		Windows:         windows,
		StrugglingCards: struggling,
	}, nil
}

// The inclusive window can span 366 learning days, but the schema and client promise a 365-day cap.
// Without the cap, a streak can appear to lose a day even when the learner misses none.
func capStreak(m service.PerformanceMetrics) service.PerformanceMetrics {
	if m.StudyStreak > statsWindowDays {
		m.StudyStreak = statsWindowDays
	}
	return m
}
