package repository_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"backend/internal/repository"
)

func TestUserRoleRepository_HasRoleTx_SeesOwnTransaction(t *testing.T) {
	ctx := t.Context()
	repo := repository.NewUserRoleRepository(testDB.GORM)
	userID := insertAuthUser(t, ctx)
	roleID := roleIDByName(t, ctx, "admin")

	tx := testDB.GORM.WithContext(ctx).Begin()
	require.NoError(t, tx.Error)
	defer tx.Rollback()
	require.NoError(t, tx.Exec("INSERT INTO user_roles (user_id, role_id) VALUES (?, ?)", userID, roleID).Error)

	inTx, err := repo.HasRoleTx(ctx, repository.NewTxForTest(tx), userID, "admin")
	require.NoError(t, err)
	require.True(t, inTx)

	outsideTx, err := repo.HasRole(ctx, userID, "admin")
	require.NoError(t, err)
	require.False(t, outsideTx)
}

// Only a real Postgres call can validate the raw advisory lock SQL.
func TestUserRoleRepository_AdminLockAndCountTx(t *testing.T) {
	// Concurrent role assignments can change the global admin count and make this test flaky.
	ctx := context.Background()
	repo := repository.NewUserRoleRepository(testDB.GORM)

	adminID := roleIDByName(t, ctx, "admin")

	var before int64
	if terr := testDB.GORM.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if lerr := repo.AcquireAdminRoleLockTx(ctx, repository.NewTxForTest(tx)); lerr != nil {
			return lerr
		}
		var cerr error
		before, cerr = repo.CountAdminsTx(ctx, repository.NewTxForTest(tx))
		return cerr
	}); terr != nil {
		t.Fatalf("lock + count (before assign): %v", terr)
	}
	if before < 0 {
		t.Errorf("CountAdminsTx: want >= 0, got %d", before)
	}

	userID := insertAuthUser(t, ctx)
	seedUserRole(t, ctx, userID, adminID)

	// A session lock could survive the first transaction's commit.
	var after int64
	if terr := testDB.GORM.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if lerr := repo.AcquireAdminRoleLockTx(ctx, repository.NewTxForTest(tx)); lerr != nil {
			return lerr
		}
		var cerr error
		after, cerr = repo.CountAdminsTx(ctx, repository.NewTxForTest(tx))
		return cerr
	}); terr != nil {
		t.Fatalf("lock + count (after assign): %v", terr)
	}
	if after != before+1 {
		t.Errorf("CountAdminsTx after assign: want %d, got %d", before+1, after)
	}
}

func TestUserRoleRepository_AdminLockAndCountTx_NilTx(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := repository.NewUserRoleRepository(testDB.GORM)

	if err := repo.AcquireAdminRoleLockTx(ctx, nil); err == nil {
		t.Error("AcquireAdminRoleLockTx(nil tx): want error, got nil")
	}
	if _, err := repo.CountAdminsTx(ctx, nil); err == nil {
		t.Error("CountAdminsTx(nil tx): want error, got nil")
	}
}
