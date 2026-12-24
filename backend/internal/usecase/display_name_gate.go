package usecase

import (
	"context"
	"errors"

	"backend/internal/auth"
	"backend/internal/domain"
	"backend/internal/repository"
	"backend/internal/usecase/ucerr"
)

type displayNameGateRepo interface {
	FindByID(ctx context.Context, id domain.UserID) (*domain.User, error)
}

type DisplayNameGate struct{ users displayNameGateRepo }

func NewDisplayNameGate(users displayNameGateRepo) *DisplayNameGate {
	if users == nil {
		panic("usecase: display name gate: nil user repository")
	}
	return &DisplayNameGate{users: users}
}

func (g *DisplayNameGate) Require(ctx context.Context) error {
	caller := auth.UserFrom(ctx)
	if caller == nil || caller.Sub == "" {
		return nil
	}
	user, err := g.users.FindByID(ctx, domain.UserID(caller.Sub))
	if errors.Is(err, repository.ErrNotFound) {
		return ucerr.ErrDisplayNameMissing
	}
	if err != nil {
		return wrapInfraErr(err, "usecase: display name gate: find user")
	}
	if !user.HasDisplayName() {
		return ucerr.ErrDisplayNameMissing
	}
	return nil
}
