package database_test

import (
	"context"
	"database/sql"
	"testing"

	"backend/internal/database"
)

// TestNewCardRatioDefaultDownUpRoundtrip checks freshly inserted defaults:
// 1/5 at head, 4/5 after rollback, and 1/5 after reapplying the target.
// Pre-existing row survival is not asserted.
func TestNewCardRatioDefaultDownUpRoundtrip(t *testing.T) {
	const (
		beforeLowerDefault uint = 20260802000000
		afterLowerDefault  uint = 20260913000000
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
	requireDefaultRatio(t, ctx, sqlDB, 1, 5)

	m, err := database.NewMigrateInstanceForTest(testDSN)
	if err != nil {
		t.Fatalf("NewMigrateInstanceForTest: %v", err)
	}
	defer func() {
		if srcErr, dbErr := m.Close(); srcErr != nil || dbErr != nil {
			t.Logf("migrate close: src_err=%v db_err=%v", srcErr, dbErr)
		}
	}()

	if err := m.Migrate(beforeLowerDefault); err != nil {
		t.Fatalf("migrate to version %d: %v", beforeLowerDefault, err)
	}
	requireDefaultRatio(t, ctx, sqlDB, 4, 5)

	if err := m.Migrate(afterLowerDefault); err != nil {
		t.Fatalf("migrate to version %d: %v", afterLowerDefault, err)
	}
	requireDefaultRatio(t, ctx, sqlDB, 1, 5)
}

func requireDefaultRatio(t *testing.T, ctx context.Context, sqlDB *sql.DB, wantNum, wantDen int) {
	t.Helper()
	userID := insertRLSAuthUser(t, ctx, sqlDB)

	var gotNum, gotDen int
	if err := sqlDB.QueryRowContext(ctx, `
		INSERT INTO public.user_preferences (user_id)
		VALUES ($1)
		RETURNING new_card_ratio_num, new_card_ratio_den
	`, userID).Scan(&gotNum, &gotDen); err != nil {
		t.Fatalf("insert user_preferences with defaults: %v", err)
	}
	if gotNum != wantNum || gotDen != wantDen {
		t.Fatalf("default ratio: got %d/%d, want %d/%d", gotNum, gotDen, wantNum, wantDen)
	}
}
