package usecase

import (
	"context"
	"errors"
	"testing"

	"gorm.io/gorm"

	"backend/internal/domain"
	"backend/internal/repository"
)

type adminRemovalGuardFake struct {
	lockErr, membershipErr, countErr error
	isAdmin                          bool
	adminCount                       int64
	lockCalls, membershipCalls       int
	countCalls                       int
	lockCallsAtMembership            int
	membershipCallsAtCount           int
	lockTx, membershipTx, countTx    repository.Tx
	targetID                         string
	roleName                         domain.RoleName
}

func (f *adminRemovalGuardFake) AcquireAdminRoleLockTx(_ context.Context, tx repository.Tx) error {
	f.lockCalls++
	f.lockTx = tx
	return f.lockErr
}

func (f *adminRemovalGuardFake) HasRoleTx(_ context.Context, tx repository.Tx, id string, role domain.RoleName) (bool, error) {
	f.membershipCalls++
	f.lockCallsAtMembership = f.lockCalls
	f.membershipTx = tx
	f.targetID, f.roleName = id, role
	return f.isAdmin, f.membershipErr
}

func (f *adminRemovalGuardFake) CountAdminsTx(_ context.Context, tx repository.Tx) (int64, error) {
	f.countCalls++
	f.membershipCallsAtCount = f.membershipCalls
	f.countTx = tx
	return f.adminCount, f.countErr
}

const (
	guardTestPrefix = "usecase: admin removal"
	guardTestTarget = "target-user"
	guardTestForbid = "cannot remove the last admin"
)

func TestGuardAdminRemovalTx_LockFailsClosed(t *testing.T) {
	t.Parallel()

	repo := &adminRemovalGuardFake{lockErr: errors.New("lock failed")}
	err := guardAdminRemovalTx(context.Background(), nil, repo, guardTestTarget, guardTestPrefix, guardTestForbid)

	assertInternalChain(t, err, "usecase: admin removal: count admins")
	if repo.membershipCalls != 0 || repo.countCalls != 0 {
		t.Fatalf("membership calls = %d, count calls = %d, want 0 each", repo.membershipCalls, repo.countCalls)
	}
}

func TestGuardAdminRemovalTx_MembershipReadUnderLock(t *testing.T) {
	t.Parallel()

	tx := &gorm.DB{}
	repo := &adminRemovalGuardFake{isAdmin: true, adminCount: 2}
	if err := guardAdminRemovalTx(context.Background(), tx, repo, guardTestTarget, guardTestPrefix, guardTestForbid); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if repo.lockCallsAtMembership != 1 || repo.membershipCallsAtCount != 1 {
		t.Errorf("lock calls at membership = %d, membership calls at count = %d, want 1 each",
			repo.lockCallsAtMembership, repo.membershipCallsAtCount)
	}
	if repo.lockTx != tx || repo.membershipTx != tx || repo.countTx != tx {
		t.Error("lock, membership and count must share the caller's transaction")
	}
	if repo.targetID != guardTestTarget || repo.roleName != domain.AdminRoleName {
		t.Errorf("membership read for (%q, %q), want (%q, %q)", repo.targetID, repo.roleName, guardTestTarget, domain.AdminRoleName)
	}
}

func TestGuardAdminRemovalTx_NonAdminSkipsCount(t *testing.T) {
	t.Parallel()

	repo := &adminRemovalGuardFake{adminCount: 1}
	if err := guardAdminRemovalTx(context.Background(), nil, repo, guardTestTarget, guardTestPrefix, guardTestForbid); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if repo.countCalls != 0 {
		t.Fatalf("count calls = %d, want 0", repo.countCalls)
	}
}

func TestGuardAdminRemovalTx_LastAdminForbidden(t *testing.T) {
	t.Parallel()

	repo := &adminRemovalGuardFake{isAdmin: true, adminCount: 1}
	err := guardAdminRemovalTx(context.Background(), nil, repo, guardTestTarget, guardTestPrefix, guardTestForbid)
	assertForbidden(t, err, guardTestForbid)
}

func TestGuardAdminRemovalTx_NotLastAdminPasses(t *testing.T) {
	t.Parallel()

	repo := &adminRemovalGuardFake{isAdmin: true, adminCount: 2}
	if err := guardAdminRemovalTx(context.Background(), nil, repo, guardTestTarget, guardTestPrefix, guardTestForbid); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestGuardAdminRemovalTx_MembershipNotFoundKeepsSentinel(t *testing.T) {
	t.Parallel()

	repo := &adminRemovalGuardFake{membershipErr: repository.ErrNotFound}
	err := guardAdminRemovalTx(context.Background(), nil, repo, guardTestTarget, guardTestPrefix, guardTestForbid)

	if !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("got %v, want repository.ErrNotFound in the chain", err)
	}
	if repo.countCalls != 0 {
		t.Fatalf("count calls = %d, want 0 after failed membership read", repo.countCalls)
	}
}

func TestGuardAdminRemovalTx_InfraErrorsUseCallerPrefix(t *testing.T) {
	t.Parallel()

	infraErr := errors.New("database unavailable")
	tests := []struct {
		name string
		repo *adminRemovalGuardFake
		want string
	}{
		{"membership", &adminRemovalGuardFake{membershipErr: infraErr}, "usecase: admin removal: check admin role"},
		{"count", &adminRemovalGuardFake{isAdmin: true, countErr: infraErr}, "usecase: admin removal: count admins"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := guardAdminRemovalTx(context.Background(), nil, tt.repo, guardTestTarget, guardTestPrefix, guardTestForbid)
			assertInternalChain(t, err, tt.want)
		})
	}
}

func TestGuardAdminRemovalTx_ContextCanceledUnwrapped(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		repo *adminRemovalGuardFake
	}{
		{"lock", &adminRemovalGuardFake{lockErr: context.Canceled}},
		{"membership", &adminRemovalGuardFake{membershipErr: context.Canceled}},
		{"count", &adminRemovalGuardFake{isAdmin: true, countErr: context.Canceled}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := guardAdminRemovalTx(context.Background(), nil, tt.repo, guardTestTarget, guardTestPrefix, guardTestForbid)
			if err != context.Canceled {
				t.Fatalf("got %v, want unwrapped context.Canceled", err)
			}
		})
	}
}
