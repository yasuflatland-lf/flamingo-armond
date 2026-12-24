package usecase

import (
	"context"

	"backend/internal/domain"
)

type UpdateLearnDisplayModeUsecase interface {
	Set(ctx context.Context, mode domain.LearnDisplayMode) (*domain.User, error)
}

type updateLearnDisplayModePrefsRepo interface {
	UpsertLearnDisplayMode(ctx context.Context, userID domain.UserID, mode string) error
}

type updateLearnDisplayModeUsersRepo interface {
	FindByID(ctx context.Context, id domain.UserID) (*domain.User, error)
}

type updateLearnDisplayModeUsecase struct {
	prefs updateLearnDisplayModePrefsRepo
	users updateLearnDisplayModeUsersRepo
}

func NewUpdateLearnDisplayMode(
	prefs updateLearnDisplayModePrefsRepo,
	users updateLearnDisplayModeUsersRepo,
) UpdateLearnDisplayModeUsecase {
	return &updateLearnDisplayModeUsecase{prefs: prefs, users: users}
}

func (u *updateLearnDisplayModeUsecase) Set(ctx context.Context, mode domain.LearnDisplayMode) (*domain.User, error) {
	return setUserPreference(ctx, func(ctx context.Context, sub domain.UserID) error {
		return u.prefs.UpsertLearnDisplayMode(ctx, sub, mode.String())
	}, u.users, "usecase: update learn display mode")
}
