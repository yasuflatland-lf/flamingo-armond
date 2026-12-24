package database_test

import (
	"context"
	"database/sql"
	"testing"

	"github.com/google/uuid"

	"backend/internal/database"
	"backend/internal/domain"
)

// Global migrations would race other tests if run in parallel.
func TestDropSwipeRecordsAfterState_DownUpRoundtrip(t *testing.T) {
	// Named versions avoid relative step counts that drift after new migrations.
	const (
		beforeDrop uint = 20260927000007
		afterDrop  uint = 20260927000008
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

	userID := insertRLSAuthUser(t, ctx, sqlDB)
	cardgroupID := insertRLSCardgroup(t, ctx, sqlDB, userID, "After state drop")
	cardID := insertRLSCard(t, ctx, sqlDB, cardgroupID, "After state drop card")
	swipeID := uuid.NewString()
	insertSwipeRecordWithID(t, ctx, sqlDB, swipeID, userID, cardID, cardgroupID)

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
	requireRestoredSwipeRecordStateValid(t, ctx, sqlDB, swipeID)
	requireSwipeRecordRowCount(t, ctx, sqlDB, swipeID, 1)
	requireSwipeRecordDifficulty(t, ctx, sqlDB, swipeID, 5.0)

	if err := m.Migrate(afterDrop); err != nil {
		t.Fatalf("migrate to version %d: %v", afterDrop, err)
	}
	requireSwipeRecordRowCount(t, ctx, sqlDB, swipeID, 1)
	requireSwipeRecordDifficulty(t, ctx, sqlDB, swipeID, 5.0)
}

func requireRestoredSwipeRecordStateValid(t *testing.T, ctx context.Context, sqlDB *sql.DB, swipeID string) {
	t.Helper()
	var got int
	if err := sqlDB.QueryRowContext(ctx,
		`SELECT state FROM public.swipe_records WHERE id = $1`,
		swipeID).Scan(&got); err != nil {
		t.Fatalf("read restored swipe_records.state: %v", err)
	}
	if !domain.FSRSPhase(got).IsValid() {
		t.Fatalf("restored swipe_records.state = %d is not a valid domain.FSRSPhase; the pre-drop mapper would reject every rolled-back row", got)
	}
}

func requireSwipeRecordDifficulty(t *testing.T, ctx context.Context, sqlDB *sql.DB, swipeID string, want float64) {
	t.Helper()
	var got float64
	if err := sqlDB.QueryRowContext(ctx,
		`SELECT difficulty FROM public.swipe_records WHERE id = $1`,
		swipeID).Scan(&got); err != nil {
		t.Fatalf("read swipe_records.difficulty: %v", err)
	}
	if got != want {
		t.Fatalf("swipe_records.difficulty = %v, want %v", got, want)
	}
}
