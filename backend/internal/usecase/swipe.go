package usecase

import (
	"context"
	"errors"
	"log/slog"

	"github.com/rotisserie/eris"

	"backend/internal/auth"
	"backend/internal/domain"
	"backend/internal/domain/service"
	"backend/internal/repository"
)

type CardRepoForSwipe interface {
	LockSwipeTargetTx(ctx context.Context, tx repository.Tx, cardID domain.CardID, cardgroupID domain.CardgroupID, ownerID domain.UserID) (repository.SwipeTarget, error)
}

type CardgroupRepoForSwipe interface {
	FindByID(ctx context.Context, id domain.CardgroupID) (*domain.Cardgroup, error)
}

type SwipeRecordRepoForSwipe interface {
	SaveReviewTx(ctx context.Context, tx repository.Tx, review domain.CardReview) error
}

type UserCardFSRSRepoForSwipe interface {
	FindByUserAndCardIDsTx(ctx context.Context, tx repository.Tx, userID string, cardIDs []string) (map[string]*domain.UserCardFSRS, error)
}

type SwipeUsecase interface {
	HandleSwipe(ctx context.Context, in HandleSwipeInput) (HandleSwipeOutcome, error)
}

type swipeUsecase struct {
	cardRepo      CardRepoForSwipe
	cardgroupRepo CardgroupRepoForSwipe
	swipeRepo     SwipeRecordRepoForSwipe
	userFSRSRepo  UserCardFSRSRepoForSwipe
	scheduler     domain.FSRSScheduler
	tx            repository.TxRunner
	clock         Clock
	logger        *slog.Logger
}

type HandleSwipeInput struct {
	CardID      string
	CardgroupID string

	Rating int
}

type SwipeOutput struct {
	CardID  string
	Counted bool
}

type HandleSwipeOutcome struct {
	Swipe      *SwipeOutput
	Validation *InputValidationInfo
}

func NewSwipeUsecase(
	tx repository.TxRunner,
	cardRepo CardRepoForSwipe,
	cardgroupRepo CardgroupRepoForSwipe,
	swipeRepo SwipeRecordRepoForSwipe,
	scheduler *service.FSRSScheduler,
	userCardFSRSRepo UserCardFSRSRepoForSwipe,
	logger *slog.Logger,
) SwipeUsecase {
	if logger == nil {
		panic("usecase: swipe: logger is required")
	}
	if scheduler == nil {
		scheduler = service.NewFSRSScheduler()
	}
	return &swipeUsecase{
		tx:            tx,
		cardRepo:      cardRepo,
		cardgroupRepo: cardgroupRepo,
		swipeRepo:     swipeRepo,
		userFSRSRepo:  userCardFSRSRepo,
		scheduler:     scheduler,
		clock:         systemClock{},
		logger:        logger,
	}
}

func (u *swipeUsecase) HandleSwipe(ctx context.Context, in HandleSwipeInput) (HandleSwipeOutcome, error) {
	user := auth.UserFrom(ctx)
	if err := requireCallerSub(user); err != nil {
		return HandleSwipeOutcome{}, err
	}
	rating, err := domain.RatingFromSwipe(in.Rating)
	if err != nil {
		// The rating error includes an internal prefix that clients should never see.
		return HandleSwipeOutcome{Validation: NewInputValidationInfo("rating", "unknown swipe rating")}, nil
	}
	if u.userFSRSRepo == nil {
		return HandleSwipeOutcome{}, eris.New("usecase: swipe: user card fsrs repository is not configured")
	}
	groupID, ok := domain.ParseID[domain.CardgroupID](in.CardgroupID)
	if !ok {
		info, err := liftValidationErr(cardgroupNotFoundInput())
		return HandleSwipeOutcome{Validation: info}, err
	}
	cardID, ok := domain.ParseID[domain.CardID](in.CardID)
	if !ok {
		return u.swipeTargetMissing(ctx, groupID, domain.UserID(user.Sub))
	}
	var card repository.SwipeTarget
	var targetMissing bool
	var counted bool
	err = runInTx(ctx, u.tx, func(tx repository.Tx) error {
		var err error
		card, err = u.cardRepo.LockSwipeTargetTx(ctx, tx, cardID, groupID, domain.UserID(user.Sub))
		if err != nil {
			targetMissing = errors.Is(err, repository.ErrNotFound)
			return wrapInfraErr(err, "usecase: swipe: find card by id")
		}

		// PostgreSQL rechecks only locked rows, so a joined schedule can be stale after a lock wait.
		// A separate READ COMMITTED statement sees the schedule committed by the other reviewer.
		now := u.clock.Now().UTC()
		byCardID, err := u.userFSRSRepo.FindByUserAndCardIDsTx(ctx, tx, user.Sub, []string{string(card.CardID)})
		if err != nil {
			return wrapInfraErr(err, "usecase: swipe: find user-card fsrs")
		}
		existing := byCardID[string(card.CardID)]
		review, err := domain.ReviewCard(u.scheduler, existing, domain.ReviewInput{
			UserID:      domain.UserID(user.Sub),
			CardID:      card.CardID,
			CardgroupID: card.CardgroupID,
			Rating:      rating,
			Now:         now,
		})
		if err != nil {
			return eris.Wrap(err, "usecase: swipe: review card")
		}
		counted = review.Admission == domain.ReviewAccepted
		switch review.Admission {
		case domain.ReviewIgnoredRepeat:
			u.logger.InfoContext(ctx, "swipe: repeat review ignored",
				"card_id", string(card.CardID),
				"learn_day_start", domain.StartOfLearnDay(now),
				"last_review", existing.State.LastReview,
			)
			return nil
		case domain.ReviewIgnoredNotDue:
			u.logger.InfoContext(ctx, "swipe: not-due review ignored",
				"card_id", string(card.CardID),
				"learn_day_end", domain.EndOfLearnDay(now),
				"due", existing.State.Due,
			)
			return nil
		case domain.ReviewAccepted:
		}

		if err := u.swipeRepo.SaveReviewTx(ctx, tx, review); err != nil {
			return wrapInfraErr(err, "usecase: swipe: save review")
		}
		return nil
	})
	if targetMissing {
		return u.swipeTargetMissing(ctx, groupID, domain.UserID(user.Sub))
	}
	if err != nil {
		return HandleSwipeOutcome{}, err
	}
	return HandleSwipeOutcome{Swipe: &SwipeOutput{CardID: string(card.CardID), Counted: counted}}, nil
}

func (u *swipeUsecase) swipeTargetMissing(ctx context.Context, cardgroupID domain.CardgroupID, userID domain.UserID) (HandleSwipeOutcome, error) {
	// Card existence must stay private until ownership is verified.
	if err := authorizeOwnedCardgroup(ctx, u.cardgroupRepo, cardgroupID, userID, cardgroupNotFoundInput()); err != nil {
		info, err := liftValidationErr(err)
		return HandleSwipeOutcome{Validation: info}, err
	}
	return HandleSwipeOutcome{Validation: NewInputValidationInfo("cardId", "card not found")}, nil
}
