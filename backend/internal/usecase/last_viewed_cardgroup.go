package usecase

import (
	"context"
	"errors"

	"github.com/rotisserie/eris"

	"backend/internal/auth"
	"backend/internal/domain"
	"backend/internal/repository"
)

type SetLastViewedCardgroupOutcome struct {
	User       *domain.User
	Validation *InputValidationInfo
}

// Checking ownership in the same SQL statement as the write avoids a race.
type LastViewedCardgroupUsecase interface {
	Set(ctx context.Context, cardgroupID string) (SetLastViewedCardgroupOutcome, error)
}

type lastViewedCardgroupRepo interface {
	UpsertLastViewedCardgroup(ctx context.Context, userID domain.UserID, cardgroupID domain.CardgroupID) error
}

type lastViewedCardgroupUsersRepo interface {
	FindByID(ctx context.Context, id domain.UserID) (*domain.User, error)
}

type lastViewedCardgroupUsecase struct {
	prefs lastViewedCardgroupRepo
	users lastViewedCardgroupUsersRepo
}

func NewLastViewedCardgroup(
	prefs lastViewedCardgroupRepo,
	users lastViewedCardgroupUsersRepo,
) LastViewedCardgroupUsecase {
	return &lastViewedCardgroupUsecase{prefs: prefs, users: users}
}

// Distinct errors for missing and unowned cardgroups would reveal other users' cardgroups.
// A concurrent deletion between EXISTS and UPDATE can cause a 23503 foreign key violation.
func (u *lastViewedCardgroupUsecase) Set(ctx context.Context, cardgroupID string) (SetLastViewedCardgroupOutcome, error) {
	caller := auth.UserFrom(ctx)
	if err := requireCallerSub(caller); err != nil {
		return SetLastViewedCardgroupOutcome{}, err
	}

	groupID, ok := domain.ParseID[domain.CardgroupID](cardgroupID)
	if !ok {
		return lastViewedCardgroupNotFound(), nil
	}
	if err := u.prefs.UpsertLastViewedCardgroup(ctx, domain.UserID(caller.Sub), groupID); err != nil {
		switch {
		case errors.Is(err, repository.ErrCardgroupNotFound):
			return lastViewedCardgroupNotFound(), nil
		case isContextDone(err):
			return SetLastViewedCardgroupOutcome{}, err
		default:
			return SetLastViewedCardgroupOutcome{}, eris.Wrap(err, "usecase: set last viewed cardgroup")
		}
	}

	// A concurrent deletion from auth.users can remove the user between the update and refetch.
	user, err := refetchUser(ctx, u.users, domain.UserID(caller.Sub), "usecase: last viewed cardgroup: refetch own user row")
	if err != nil {
		return SetLastViewedCardgroupOutcome{}, err
	}
	return SetLastViewedCardgroupOutcome{User: user}, nil
}

func lastViewedCardgroupNotFound() SetLastViewedCardgroupOutcome {
	return SetLastViewedCardgroupOutcome{
		Validation: NewInputValidationInfo("cardgroupId", "cardgroup not found or not owned"),
	}
}
