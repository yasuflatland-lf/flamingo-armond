package usecase

import (
	"context"
	"errors"
	"log/slog"

	"github.com/rotisserie/eris"

	"backend/internal/auth"
	"backend/internal/domain"
	"backend/internal/repository"
	"backend/internal/usecase/ucerr"
)

type UserRepository interface {
	FindByID(ctx context.Context, id domain.UserID) (*domain.User, error)
	Update(ctx context.Context, id domain.UserID, patch repository.UserUpdate) (*domain.User, error)
	DeleteAuthUserTx(ctx context.Context, tx repository.Tx, id domain.UserID) error
	AuthUserExists(ctx context.Context, id domain.UserID) (bool, error)
}

type UserRolesRepository interface {
	AcquireAdminRoleLockTx(ctx context.Context, tx repository.Tx) error
	HasRoleTx(ctx context.Context, tx repository.Tx, userID domain.UserID, roleName domain.RoleName) (bool, error)
	CountAdminsTx(ctx context.Context, tx repository.Tx) (int64, error)
}

type UserUsecase interface {
	Me(ctx context.Context) (*domain.User, error)
	UpdateUser(ctx context.Context, in UpdateUserInput) (UpdateProfileOutcome, error)
	DeleteMyAccount(ctx context.Context) error
}

type userUsecase struct {
	repo   UserRepository
	roles  UserRolesRepository
	tx     repository.TxRunner
	logger *slog.Logger
}

func NewUserUsecase(tx repository.TxRunner, repo UserRepository, roles UserRolesRepository, logger *slog.Logger) UserUsecase {
	if logger == nil {
		panic("usecase: user: logger is required")
	}
	return &userUsecase{repo: repo, roles: roles, tx: tx, logger: logger}
}

func (u *userUsecase) Me(ctx context.Context) (*domain.User, error) {
	user := auth.UserFrom(ctx)
	if err := requireCallerSub(user); err != nil {
		return nil, err
	}
	appUser, err := u.repo.FindByID(ctx, domain.UserID(user.Sub))
	if err == nil {
		return appUser, nil
	}
	if errors.Is(err, repository.ErrNotFound) {
		// A valid JWT can outlive a deleted account, while a new account may still be waiting for handle_new_user.
		// The client needs an authentication failure to sign out a deleted account.
		exists, existsErr := u.repo.AuthUserExists(ctx, domain.UserID(user.Sub))
		if existsErr != nil {
			return nil, wrapInfraErr(existsErr, "usecase: user: me: auth user exists")
		}
		if !exists {
			return nil, ucerr.ErrUnauthenticated
		}
		u.logger.WarnContext(ctx, "user row missing for authenticated user; returning empty user",
			"user_id", user.Sub)
		return &domain.User{ID: domain.UserID(user.Sub)}, nil
	}
	return nil, wrapInfraErr(err, "usecase: user: me: find user by ID")
}

type UpdateUserInput struct {
	DisplayName string
	Bio         *string
}

type UpdateProfileOutcome struct {
	User       *domain.User
	Validation *InputValidationInfo
}

func (u *userUsecase) UpdateUser(ctx context.Context, in UpdateUserInput) (UpdateProfileOutcome, error) {
	user := auth.UserFrom(ctx)
	if err := requireCallerSub(user); err != nil {
		return UpdateProfileOutcome{}, err
	}

	patch, info, err := buildUserProfilePatch(&in.DisplayName, in.Bio)
	if err != nil {
		return UpdateProfileOutcome{}, err
	}
	if info != nil {
		return UpdateProfileOutcome{Validation: info}, nil
	}

	appUser, err := u.repo.Update(ctx, domain.UserID(user.Sub), patch)
	if err != nil {
		return UpdateProfileOutcome{}, wrapInfraErr(err, "usecase: user: update: update user")
	}

	return UpdateProfileOutcome{User: appUser}, nil
}

func buildUserProfilePatch(displayName *string, bio *string) (repository.UserUpdate, *InputValidationInfo, error) {
	patch := repository.UserUpdate{}
	if displayName != nil {
		dn, err := domain.ParseDisplayName(*displayName)
		if err != nil {
			info, perr := liftValidationErr(translateDisplayNameErr(err))
			if perr != nil {
				return repository.UserUpdate{}, nil, perr
			}
			return repository.UserUpdate{}, info, nil
		}
		name := string(dn)
		patch.DisplayName = &name
	}
	if bio != nil {
		b, err := domain.ParseBio(bio)
		if err != nil {
			info, perr := liftValidationErr(translateBioErr(err))
			if perr != nil {
				return repository.UserUpdate{}, nil, perr
			}
			return repository.UserUpdate{}, info, nil
		}
		patch.Bio = b.Ptr()
	}
	return patch, nil, nil
}

// ON DELETE CASCADE removes public.users and its child rows.
// The advisory lock prevents concurrent role changes from invalidating the last-admin check.
func (u *userUsecase) DeleteMyAccount(ctx context.Context) error {
	caller := auth.UserFrom(ctx)
	if err := requireCallerSub(caller); err != nil {
		return err
	}

	if u.roles == nil {
		return eris.New("usecase: user: delete my account: admin guard deps not configured")
	}
	return runInTx(ctx, u.tx, func(tx repository.Tx) error {
		if gerr := guardAdminRemovalTx(
			ctx,
			tx,
			u.roles,
			domain.UserID(caller.Sub),
			"usecase: user: delete my account",
			"cannot delete the last admin account; promote another admin first",
		); gerr != nil {
			return gerr
		}

		if derr := u.repo.DeleteAuthUserTx(ctx, tx, domain.UserID(caller.Sub)); derr != nil {
			if errors.Is(derr, repository.ErrNotFound) {
				return nil
			}
			return wrapInfraErr(derr, "usecase: user: delete my account")
		}
		return nil
	})
}
