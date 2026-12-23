package usecase

import (
	"context"

	"backend/internal/domain"
	"backend/internal/repository"
)

type cardgroupAdmissionRepo interface {
	AcquireUserCardgroupLockTx(ctx context.Context, tx repository.Tx, userID string) error
	CountByOwnerTx(ctx context.Context, tx repository.Tx, ownerID string) (int64, error)
}

type AdminRoleTxReader interface {
	HasRoleTx(ctx context.Context, tx repository.Tx, userID string, roleName domain.RoleName) (bool, error)
}

func lockOwnerCardgroupsTx(ctx context.Context, tx repository.Tx, repo cardgroupAdmissionRepo, owner domain.UserID) error {
	return wrapInfraErr(repo.AcquireUserCardgroupLockTx(ctx, tx, string(owner)), "acquire owner cardgroup lock")
}

func countOwnerCardgroupsTx(ctx context.Context, tx repository.Tx, repo cardgroupAdmissionRepo, owner domain.UserID) (int64, error) {
	count, err := repo.CountByOwnerTx(ctx, tx, string(owner))
	return count, wrapInfraErr(err, "count owner cardgroups")
}

func admitNewCardgroupTx(ctx context.Context, tx repository.Tx, repo cardgroupAdmissionRepo, roles AdminRoleTxReader, owner domain.UserID) (domain.CardgroupQuota, error) {
	if err := lockOwnerCardgroupsTx(ctx, tx, repo, owner); err != nil {
		return domain.CardgroupQuota{}, err
	}
	// Under READ COMMITTED, this sees demotions committed while waiting for the lock.
	exempt, err := roles.HasRoleTx(ctx, tx, string(owner), domain.AdminRoleName)
	if err != nil {
		return domain.CardgroupQuota{}, wrapInfraErr(err, "read admin role")
	}
	count, err := countOwnerCardgroupsTx(ctx, tx, repo, owner)
	if err != nil {
		return domain.CardgroupQuota{}, err
	}
	return domain.NewCardgroupQuota(count, exempt), nil
}

func cardgroupLimitInfo(q domain.CardgroupQuota) *CardgroupLimitInfo {
	if !q.Reached() {
		return nil
	}
	return &CardgroupLimitInfo{Limit: domain.GeneralUserCardgroupLimit, Current: q.Current()}
}
