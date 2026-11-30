package usecase

import (
	"context"

	"backend/internal/domain"
	"backend/internal/repository"
	"backend/internal/usecase/ucerr"
)

// adminRemovalGuardRepo is satisfied by adminUserRoleRepository and UserRolesRepository.
type adminRemovalGuardRepo interface {
	AcquireAdminRoleLockTx(ctx context.Context, tx repository.Tx) error
	HasRoleTx(ctx context.Context, tx repository.Tx, userID string, roleName domain.RoleName) (bool, error)
	CountAdminsTx(ctx context.Context, tx repository.Tx) (int64, error)
}

// guardAdminRemovalTx enforces the invariant that the system always has an admin.
// It guards EditUser's demote-other branch, DeleteUser, and DeleteMyAccount.
//
// It acquires the advisory lock, then uses HasRoleTx to check whether targetID
// has the admin role. It skips the count for non-admin targets. Otherwise, it
// calls CountAdminsTx and returns a forbidden error with forbidMsg if
// domain.IsLastAdmin reports that the target is the last admin.
//
// Locking after the membership read would reopen the race. A target read as a
// non-admin could be promoted concurrently, so the mutation could commit
// against the last admin after skipping the count. Without the lock, the count
// is a time-of-check/time-of-use race. Two callers demoting each other could
// each see two admins, both pass the check, and both commit, leaving zero admins.
// The caller must run the guarded mutation in the same transaction so it
// commits while holding the lock.
//
// Callers supply wrapPrefix and forbidMsg. The shared-helper rule in
// .claude/rules/error-wrapping.md uses the caller's prefix to attribute repository
// failures to the calling module. Lock and count failures wrap as
// "<wrapPrefix>: count admins" and membership failures as
// "<wrapPrefix>: check admin role". repository.ErrNotFound remains detectable
// through the wrap, and context cancellation errors pass through unchanged.
func guardAdminRemovalTx(ctx context.Context, tx repository.Tx, repo adminRemovalGuardRepo, targetID, wrapPrefix, forbidMsg string) error {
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
