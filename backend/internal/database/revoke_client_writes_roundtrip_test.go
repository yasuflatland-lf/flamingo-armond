package database_test

import (
	"context"
	"testing"

	"backend/internal/database"
)

func TestRevokeClientWritesDownUpRoundtrip(t *testing.T) {
	const (
		beforeRevokeWrites uint = 20260913000000
		afterRevokeWrites  uint = 20260927000001
	)

	ctx := context.Background()
	db := openMigratedDB(t)
	defer db.Close()
	t.Cleanup(func() {
		if err := database.Migrate(testDSN); err != nil {
			t.Errorf("restore latest migration: %v", err)
		}
	})
	sqlDB := sqlDBForTest(t, db)
	requireAPIWritePrivileges(t, ctx, sqlDB, false)
	requireDefaultAPIWritePrivileges(t, ctx, sqlDB, false)

	m, err := database.NewMigrateInstanceForTest(testDSN)
	if err != nil {
		t.Fatalf("NewMigrateInstanceForTest: %v", err)
	}
	defer func() {
		if srcErr, dbErr := m.Close(); srcErr != nil || dbErr != nil {
			t.Logf("migrate close: src_err=%v db_err=%v", srcErr, dbErr)
		}
	}()
	if err := m.Migrate(beforeRevokeWrites); err != nil {
		t.Fatalf("migrate to version %d: %v", beforeRevokeWrites, err)
	}
	requireAPIWritePrivileges(t, ctx, sqlDB, true)
	requireDefaultAPIWritePrivileges(t, ctx, sqlDB, true)
	if err := m.Migrate(afterRevokeWrites); err != nil {
		t.Fatalf("migrate to version %d: %v", afterRevokeWrites, err)
	}
	requireAPIWritePrivileges(t, ctx, sqlDB, false)
	requireDefaultAPIWritePrivileges(t, ctx, sqlDB, false)
}
