package usecase

import (
	"context"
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
	FindByID(ctx context.Context, id domain.CardgroupID) (*domain.Cardgroup, error)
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
}

func NewLearnUsecase(
	cardRepo CardRepoForLearn,
	cardgroupRepo CardgroupRepoForLearn,
	userPrefs UserPrefsForLearn,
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
	return &learnUsecase{
		cardRepo:      cardRepo,
		cardgroupRepo: cardgroupRepo,
		userPrefs:     userPrefs,
		ordering:      service.NewOrderingPolicy(),
		clock:         systemClock{},
	}
}

func (u *learnUsecase) authorizeCardgroupForLearn(ctx context.Context, cardgroupID domain.CardgroupID) (*auth.AuthUser, error) {
	user := auth.UserFrom(ctx)
	if err := requireCallerSub(user); err != nil {
		return nil, err
	}
	if err := authorizeOwnedCardgroup(ctx, u.cardgroupRepo, cardgroupID, domain.UserID(user.Sub), cardgroupNotFoundInput()); err != nil {
		return nil, err
	}
	return user, nil
}

func (u *learnUsecase) NextDueCards(ctx context.Context, cardgroupID string, limit *int) ([]domain.DueCard, error) {
	groupID := domain.CardgroupID(cardgroupID)
	user, err := u.authorizeCardgroupForLearn(ctx, groupID)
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
	candidates, err := u.cardRepo.FindDueCardsForUser(ctx, domain.UserID(user.Sub), groupID, domain.NewLearnWindow(now), n)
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
	groupID := domain.CardgroupID(cardgroupID)
	user, err := u.authorizeCardgroupForLearn(ctx, groupID)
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
	rows, err := u.cardRepo.FindPracticeCardsForUser(ctx, domain.UserID(user.Sub), groupID, reviewedAfter, n)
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
		return defaultLearnNextDueLimit
	}
	if limit > maxLearnNextDueLimit {
		return maxLearnNextDueLimit
	}
	return limit
}

// Practice targets the whole pool, so a page-sized default would cut the session short.
func (u *learnUsecase) clampPracticeLimit(limit int) int {
	if limit <= 0 {
		return maxLearnNextDueLimit
	}
	if limit > maxLearnNextDueLimit {
		return maxLearnNextDueLimit
	}
	return limit
}
