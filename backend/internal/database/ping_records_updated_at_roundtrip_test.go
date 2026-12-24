package database_test

import (
	"context"
	"database/sql"
	"testing"

	"backend/internal/database"
)

// Parallel execution would race other tests because migrations change global suite state.
func TestDropPingRecordsUpdatedAt_DownUpRoundtrip(t *testing.T) {
	// Named versions avoid relative step counts that drift after new migrations.
	const (
		beforeDrop uint = 20260927000006
		afterDrop  uint = 20260927000007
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

	var pingID string
	if err := sqlDB.QueryRowContext(ctx,
		`INSERT INTO public.ping_records DEFAULT VALUES RETURNING id`).Scan(&pingID); err != nil {
		t.Fatalf("seed ping_records: %v", err)
	}
	defer func() {
		if _, err := sqlDB.ExecContext(ctx, `DELETE FROM public.ping_records WHERE id = $1`, pingID); err != nil {
			t.Errorf("delete seeded ping_records row: %v", err)
		}
	}()

	m, err := database.NewMigrateInstanceForTest(testDSN)
	if err != nil {
		t.Fatalf("NewMigrateInstanceForTest: %v", err)
	}
	defer func() {
		if srcErr, dbErr := m.Close(); srcErr != nil || dbErr != nil {
			t.Logf("migrate close: src_err=%v db_err=%v", srcErr, dbErr)
		}
	}()

	if err := m.Migrate(beforeDrop); err != nil {
		t.Fatalf("migrate to version %d: %v", beforeDrop, err)
	}
	requirePingRecordRowCount(t, ctx, sqlDB, pingID, 1)

	if err := m.Migrate(afterDrop); err != nil {
		t.Fatalf("migrate to version %d: %v", afterDrop, err)
	}
	requirePingRecordRowCount(t, ctx, sqlDB, pingID, 1)
}

func requirePingRecordRowCount(t *testing.T, ctx context.Context, sqlDB *sql.DB, pingID string, want int) {
	t.Helper()
	var got int
	if err := sqlDB.QueryRowContext(ctx,
		`SELECT count(*) FROM public.ping_records WHERE id = $1`, pingID).Scan(&got); err != nil {
		t.Fatalf("count ping_records row %s: %v", pingID, err)
	}
	if got != want {
		t.Fatalf("ping_records row %s count = %d, want %d", pingID, got, want)
	}
}
