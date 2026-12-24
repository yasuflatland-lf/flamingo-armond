package usecase

import (
	"context"

	"backend/internal/domain"
	"backend/internal/repository"
	"backend/internal/usecase/ucerr"
)

type adminRemovalGuardRepo interface {
	AcquireAdminRoleLockTx(ctx context.Context, tx repository.Tx) error
	HasRoleTx(ctx context.Context, tx repository.Tx, userID domain.UserID, roleName domain.RoleName) (bool, error)
	CountAdminsTx(ctx context.Context, tx repository.Tx) (int64, error)
}

// Lock before checking membership so a concurrent promotion cannot bypass the count.
// Hold the lock through commit so two admins cannot both pass the count and demote each other.
func guardAdminRemovalTx(ctx context.Context, tx repository.Tx, repo adminRemovalGuardRepo, targetID domain.UserID, wrapPrefix, forbidMsg string) error {
	if err := repo.AcquireAdminRoleLockTx(ctx, tx); err != nil {
		return wrapInfraErr(err, wrapPrefix+": count admins")
	}
	isAdmin, err := repo.HasRoleTx(ctx, tx, targetID, domain.AdminRoleName)
	if err != nil {
		return wrapInfraErr(err, wrapPrefix+": check admin role")
	}
	if !isAdmin {
		return nil
	}
	n, err := repo.CountAdminsTx(ctx, tx)
	if err != nil {
		return wrapInfraErr(err, wrapPrefix+": count admins")
	}
	if domain.IsLastAdmin(n) {
		return ucerr.NewForbiddenError(forbidMsg)
	}
	return nil
}
