package usecase

import (
	"context"
	"errors"

	"backend/internal/auth"
	"backend/internal/domain"
	"backend/internal/repository"
	"backend/internal/usecase/ucerr"

	"github.com/rotisserie/eris"
)

type AdminChecker interface {
	IsAdmin(ctx context.Context, userID domain.UserID) (bool, error)
}

type AdminGate struct {
	checker AdminChecker
	roles   adminCallerTxRepo
}

func NewAdminGate(checker AdminChecker, roles adminCallerTxRepo) *AdminGate {
	if checker == nil {
		panic("usecase: admin gate: checker must not be nil")
	}
	if roles == nil {
		panic("usecase: admin gate: role reader must not be nil")
	}
	return &AdminGate{checker: checker, roles: roles}
}

// RunWriteTx re-checks the caller's admin role under the admin lock before running fn.
func (g *AdminGate) RunWriteTx(ctx context.Context, run repository.TxRunner, callerID domain.UserID, wrapPrefix string, fn func(tx repository.Tx) error) error {
	return runInTx(ctx, run, func(tx repository.Tx) error {
		if err := requireAdminCallerTx(ctx, tx, g.roles, callerID, wrapPrefix); err != nil {
			return err
		}
		return fn(tx)
	})
}

// An empty callerPrefix produces a malformed error_chain entry.
func (g *AdminGate) Require(ctx context.Context, callerPrefix string) (callerID domain.UserID, err error) {
	caller := auth.UserFrom(ctx)
	if err := requireCallerSub(caller); err != nil {
		return "", err
	}
	callerID = domain.UserID(caller.Sub)
	isAdmin, err := g.checker.IsAdmin(ctx, callerID)
	if err != nil {
		if isContextDone(err) || errors.Is(err, ucerr.ErrUnauthenticated) {
			return "", err
		}
		if _, ok := errors.AsType[*ucerr.ForbiddenError](err); ok {
			return "", err
		}
		return "", eris.Wrap(err, callerPrefix)
	}
	if !isAdmin {
		return "", ucerr.NewForbiddenError("admin only")
	}
	return callerID, nil
}

type adminCallerTxRepo interface {
	AcquireAdminRoleLockTx(ctx context.Context, tx repository.Tx) error
	HasRoleTx(ctx context.Context, tx repository.Tx, userID domain.UserID, roleName domain.RoleName) (bool, error)
}

// A concurrent demotion can invalidate the initial admin check.
func requireAdminCallerTx(ctx context.Context, tx repository.Tx, repo adminCallerTxRepo, callerID domain.UserID, wrapPrefix string) error {
	if err := repo.AcquireAdminRoleLockTx(ctx, tx); err != nil {
		return wrapInfraErr(err, wrapPrefix+": lock admin role")
	}
	isAdmin, err := repo.HasRoleTx(ctx, tx, callerID, domain.AdminRoleName)
	if err != nil {
		return wrapInfraErr(err, wrapPrefix+": check caller admin role")
	}
	if !isAdmin {
		return ucerr.NewForbiddenError("admin only")
	}
	return nil
}
