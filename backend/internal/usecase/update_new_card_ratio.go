package usecase

import (
	"context"
	"errors"

	"github.com/rotisserie/eris"

	"backend/internal/auth"
	"backend/internal/domain"
	"backend/internal/usecase/ucerr"
)

type UpdateNewCardRatioUsecase interface {
	Set(ctx context.Context, numerator, denominator int) (*domain.User, error)
}

type updateNewCardRatioPrefsRepo interface {
	UpsertNewCardRatio(ctx context.Context, userID domain.UserID, num, den int) error
}

type updateNewCardRatioUsersRepo interface {
	FindByID(ctx context.Context, id domain.UserID) (*domain.User, error)
}

type updateNewCardRatioUsecase struct {
	prefs updateNewCardRatioPrefsRepo
	users updateNewCardRatioUsersRepo
}

func NewUpdateNewCardRatio(
	prefs updateNewCardRatioPrefsRepo,
	users updateNewCardRatioUsersRepo,
) UpdateNewCardRatioUsecase {
	return &updateNewCardRatioUsecase{prefs: prefs, users: users}
}

func (u *updateNewCardRatioUsecase) Set(ctx context.Context, numerator, denominator int) (*domain.User, error) {
	// Authenticate before validation to avoid revealing ratio bounds to anonymous callers.
	if err := requireCallerSub(auth.UserFrom(ctx)); err != nil {
		return nil, err
	}

	ratio, err := domain.ParseNewCardRatio(numerator, denominator)
	if err != nil {
		return nil, translateNewCardRatioErr(err)
	}

	return setUserPreference(ctx, func(ctx context.Context, sub domain.UserID) error {
		return u.prefs.UpsertNewCardRatio(ctx, sub, ratio.Numerator(), ratio.Denominator())
	}, u.users, "usecase: update new card ratio")
}

// Keep the message generic to avoid exposing internal bounds.
func translateNewCardRatioErr(err error) error {
	if err == nil {
		return nil
	}
	switch {
	case errors.Is(err, domain.ErrNewCardRatioShareOutOfRange),
		errors.Is(err, domain.ErrNewCardRatioNewShareTooHigh):
		return ucerr.NewValidationError("numerator", "invalid new-card ratio")
	case errors.Is(err, domain.ErrNewCardRatioDenominatorNotPositive),
		errors.Is(err, domain.ErrNewCardRatioDenominatorTooLarge),
		errors.Is(err, domain.ErrNewCardRatioDenominatorNotRepresentable):
		return ucerr.NewValidationError("denominator", "invalid new-card ratio")
	default:
		return eris.Wrap(err, "usecase: update new card ratio: translate ratio error")
	}
}
