package database_test

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"backend/internal/database"
)

func databaseNow(t *testing.T, ctx context.Context, sqlDB *sql.DB) time.Time {
	t.Helper()
	var now time.Time
	require.NoError(t, sqlDB.QueryRowContext(ctx, `SELECT now()`).Scan(&now))
	return now
}

func insertCardgroupWithUpdatedAt(
	t *testing.T,
	ctx context.Context,
	sqlDB *sql.DB,
	ownerID string,
	updatedAt time.Time,
) (string, time.Time) {
	t.Helper()
	id := uuid.NewString()
	var persisted time.Time
	err := sqlDB.QueryRowContext(ctx, `
		INSERT INTO public.cardgroups (id, owner_id, name, updated_at)
		VALUES ($1, $2, $3, $4)
		RETURNING updated_at
	`, id, ownerID, "updated-at-roundtrip-"+id, updatedAt).Scan(&persisted)
	require.NoError(t, err)
	return id, persisted
}

func requireWithinDatabaseWindow(t *testing.T, got, before, after time.Time) {
	t.Helper()
	require.False(t, got.Before(before), "updated_at %v is before database baseline %v", got, before)
	require.False(t, got.After(after), "updated_at %v is after database ceiling %v", got, after)
}

// Global migrations would race other tests if run in parallel.
func TestUpdatedAtTriggersDownUpRoundtrip(t *testing.T) {
	const (
		beforeUpdatedAtTriggers uint = 20260722000000
		afterUpdatedAtTriggers  uint = 20260723000000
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
	ownerID := insertAuthUserForAdmin(t, ctx, db)
	sentinel := time.Unix(1, 0).UTC()

	beforeInsert := databaseNow(t, ctx, sqlDB)
	cardgroupID, insertedAt := insertCardgroupWithUpdatedAt(t, ctx, sqlDB, ownerID, sentinel)
	afterInsert := databaseNow(t, ctx, sqlDB)
	requireWithinDatabaseWindow(t, insertedAt, beforeInsert, afterInsert)

	_, err := sqlDB.ExecContext(ctx, `SELECT pg_sleep(0.01)`)
	require.NoError(t, err)
	var updatedAt time.Time
	err = sqlDB.QueryRowContext(ctx, `
		UPDATE public.cardgroups
		SET name = name || '-updated'
		WHERE id = $1
		RETURNING updated_at
	`, cardgroupID).Scan(&updatedAt)
	require.NoError(t, err)
	require.True(t, updatedAt.After(insertedAt), "UPDATE must advance updated_at")

	m, err := database.NewMigrateInstanceForTest(testDSN)
	require.NoError(t, err)
	defer func() {
		if srcErr, dbErr := m.Close(); srcErr != nil || dbErr != nil {
			t.Logf("migrate close: src_err=%v db_err=%v", srcErr, dbErr)
		}
	}()

	require.NoError(t, m.Migrate(beforeUpdatedAtTriggers), "migrate to version %d", beforeUpdatedAtTriggers)
	_, legacyInsertedAt := insertCardgroupWithUpdatedAt(t, ctx, sqlDB, ownerID, sentinel)
	require.True(t, sentinel.Equal(legacyInsertedAt), "down migration must preserve supplied updated_at")

	require.NoError(t, m.Migrate(afterUpdatedAtTriggers), "migrate to version %d", afterUpdatedAtTriggers)
	beforeReappliedInsert := databaseNow(t, ctx, sqlDB)
	_, reappliedInsertedAt := insertCardgroupWithUpdatedAt(t, ctx, sqlDB, ownerID, sentinel)
	afterReappliedInsert := databaseNow(t, ctx, sqlDB)
	requireWithinDatabaseWindow(t, reappliedInsertedAt, beforeReappliedInsert, afterReappliedInsert)
}
