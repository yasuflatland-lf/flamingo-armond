package usecase

import (
	"context"
	"fmt"
	"time"

	"backend/internal/auth"
	"backend/internal/domain"
	"backend/internal/domain/service"
)

const (
	defaultLearnNextDueLimit = domain.DefaultLearnSessionSize
	maxLearnNextDueLimit     = 100
)

type CardRepoForLearn interface {
	FindDueCardsForUser(ctx context.Context, userID domain.UserID, cardgroupID domain.CardgroupID, window domain.LearnWindow, limit int) (domain.LearnQueueCandidates, error)
	FindPracticeCardsForUser(ctx context.Context, userID domain.UserID, cardgroupID domain.CardgroupID, reviewedAfter time.Time, limit int) ([]domain.DueCard, error)
}

type CardgroupRepoForLearn interface {
	FindByID(ctx context.Context, id string) (*domain.Cardgroup, error)
}

type UserPrefsForLearn interface {
	Load(ctx context.Context, userID string) (*domain.UserPreference, error)
}

type LearnUsecase interface {
	NextDueCards(ctx context.Context, cardgroupID string, limit *int) ([]domain.DueCard, error)
	PracticeTodaysCards(ctx context.Context, cardgroupID string, limit *int) ([]domain.DueCard, error)
}

type learnUsecase struct {
	cardRepo      CardRepoForLearn
	cardgroupRepo CardgroupRepoForLearn
	userPrefs     UserPrefsForLearn
	ordering      *service.OrderingPolicy
	clock         Clock
	defaultLimit  int
	maxLimit      int
}

func NewLearnUsecase(
	cardRepo CardRepoForLearn,
	cardgroupRepo CardgroupRepoForLearn,
	userPrefs UserPrefsForLearn,
	ordering *service.OrderingPolicy,
	defaultLimit, maxLimit int,
	clock Clock,
) LearnUsecase {
	if cardRepo == nil {
		panic("usecase: learn: cardRepo must not be nil")
	}
	if cardgroupRepo == nil {
		panic("usecase: learn: cardgroupRepo must not be nil")
	}
	if userPrefs == nil {
		panic("usecase: learn: userPrefs must not be nil")
	}
	if ordering == nil {
		ordering = service.NewOrderingPolicy()
	}
	if clock == nil {
		clock = systemClock{}
	}
	if defaultLimit <= 0 {
		defaultLimit = defaultLearnNextDueLimit
	}
	if maxLimit <= 0 {
		maxLimit = maxLearnNextDueLimit
	}
	if defaultLimit > maxLimit {
		panic(fmt.Sprintf("usecase: learn: defaultLimit (%d) must not exceed maxLimit (%d)", defaultLimit, maxLimit))
	}
	return &learnUsecase{
		cardRepo:      cardRepo,
		cardgroupRepo: cardgroupRepo,
		userPrefs:     userPrefs,
		ordering:      ordering,
		clock:         clock,
		defaultLimit:  defaultLimit,
		maxLimit:      maxLimit,
	}
}

func (u *learnUsecase) authorizeCardgroupForLearn(ctx context.Context, cardgroupID string) (*auth.AuthUser, error) {
	user := auth.UserFrom(ctx)
	if err := requireCallerSub(user); err != nil {
		return nil, err
	}
	if err := authorizeOwnedCardgroup(ctx, u.cardgroupRepo, domain.CardgroupID(cardgroupID), domain.UserID(user.Sub), cardgroupNotFound("cardgroupId")); err != nil {
		return nil, err
	}
	return user, nil
}

func (u *learnUsecase) NextDueCards(ctx context.Context, cardgroupID string, limit *int) ([]domain.DueCard, error) {
	user, err := u.authorizeCardgroupForLearn(ctx, cardgroupID)
	if err != nil {
		return nil, err
	}
	n := 0
	if limit != nil {
		n = *limit
	}
	n = u.clampLimit(n)
	now := u.clock.Now().UTC()
	// FSRS gives no scheduling credit for repeat reviews on the same UTC date.
	candidates, err := u.cardRepo.FindDueCardsForUser(ctx, domain.UserID(user.Sub), domain.CardgroupID(cardgroupID), domain.NewLearnWindow(now), n)
	if err != nil {
		return nil, wrapInfraErr(err, "usecase: learn: find due cards")
	}
	pref, err := u.userPrefs.Load(ctx, user.Sub)
	if err != nil {
		return nil, wrapInfraErr(err, "usecase: learn: load user preference")
	}
	return u.ordering.Compose(candidates, pref.EffectiveNewCardRatio(), n), nil
}

func (u *learnUsecase) PracticeTodaysCards(ctx context.Context, cardgroupID string, limit *int) ([]domain.DueCard, error) {
	user, err := u.authorizeCardgroupForLearn(ctx, cardgroupID)
	if err != nil {
		return nil, err
	}
	n := 0
	if limit != nil {
		n = *limit
	}
	n = u.clampPracticeLimit(n)
	now := u.clock.Now().UTC()
	reviewedAfter := domain.NewLearnWindow(now).PracticeReviewedAfter()
	rows, err := u.cardRepo.FindPracticeCardsForUser(ctx, domain.UserID(user.Sub), domain.CardgroupID(cardgroupID), reviewedAfter, n)
	if err != nil {
		return nil, wrapInfraErr(err, "usecase: learn: find practice cards")
	}
	// The server already randomizes practice cards.
	if rows == nil {
		return []domain.DueCard{}, nil
	}
	return rows, nil
}

func (u *learnUsecase) clampLimit(limit int) int {
	if limit <= 0 {
		return u.defaultLimit
	}
	if limit > u.maxLimit {
		return u.maxLimit
	}
	return limit
}

// Practice targets the whole pool, so a page-sized default would cut the session short.
func (u *learnUsecase) clampPracticeLimit(limit int) int {
	if limit <= 0 {
		return u.maxLimit
	}
	if limit > u.maxLimit {
		return u.maxLimit
	}
	return limit
}
