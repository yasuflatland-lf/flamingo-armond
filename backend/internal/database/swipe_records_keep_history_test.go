package database_test

import (
	"context"
	"database/sql"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"backend/internal/database"
)

func requireSwipeDeleteRules(t *testing.T, ctx context.Context, db *sql.DB, referenceRule string) {
	t.Helper()
	rows, err := db.QueryContext(ctx, `
		SELECT a.attname, c.confdeltype
		FROM pg_constraint c
		LEFT JOIN pg_attribute a ON a.attrelid = c.conrelid AND c.conkey = ARRAY[a.attnum]
		WHERE c.conrelid = 'public.swipe_records'::regclass AND c.contype = 'f'`)
	require.NoError(t, err)
	defer rows.Close()

	type rule struct{ column, action string }
	var got []rule
	for rows.Next() {
		var r rule
		require.NoError(t, rows.Scan(&r.column, &r.action))
		got = append(got, r)
	}
	require.NoError(t, rows.Err())
	require.ElementsMatch(t, []rule{
		{"user_id", "c"},
		{"card_id", referenceRule},
		{"cardgroup_id", referenceRule},
	}, got)
}

func TestSwipeRecordsForeignKeyDeleteRules(t *testing.T) {
	db := openMigratedDB(t)
	defer db.Close()
	requireSwipeDeleteRules(t, context.Background(), sqlDBForTest(t, db), "n")
}

func TestSwipeRecordsReferencesAreNullable(t *testing.T) {
	ctx := context.Background()
	db := openMigratedDB(t)
	defer db.Close()
	sqlDB := sqlDBForTest(t, db)
	requireColumnNullable(t, ctx, sqlDB, "swipe_records", "card_id")
	requireColumnNullable(t, ctx, sqlDB, "swipe_records", "cardgroup_id")
}

func TestSwipeRecordsKeepHistoryDownUpRoundtrip(t *testing.T) {
	const (
		beforeKeepHistory uint = 20261219000001
		keepHistory       uint = 20261224000001
	)
	ctx := context.Background()
	db := openMigratedDB(t)
	defer db.Close()
	t.Cleanup(func() {
		require.NoError(t, database.Migrate(testDSN))
	})

	sqlDB := sqlDBForTest(t, db)
	userID := insertRLSAuthUser(t, ctx, sqlDB)
	groupID := insertRLSCardgroup(t, ctx, sqlDB, userID, "Review history")
	cardID := insertRLSCard(t, ctx, sqlDB, groupID, "Review card")
	swipeID := uuid.NewString()
	insertSwipeRecordWithID(t, ctx, sqlDB, swipeID, userID, cardID, groupID)
	_, err := sqlDB.ExecContext(ctx, `DELETE FROM public.cards WHERE id = $1`, cardID)
	require.NoError(t, err)
	var missingCard bool
	require.NoError(t, sqlDB.QueryRowContext(ctx,
		`SELECT card_id IS NULL FROM public.swipe_records WHERE id = $1`, swipeID).Scan(&missingCard))
	require.True(t, missingCard)

	m, err := database.NewMigrateInstanceForTest(testDSN)
	require.NoError(t, err)
	defer func() {
		if srcErr, dbErr := m.Close(); srcErr != nil || dbErr != nil {
			t.Logf("migrate close: src_err=%v db_err=%v", srcErr, dbErr)
		}
	}()

	require.NoError(t, m.Migrate(beforeKeepHistory))
	requireSwipeRecordRowCount(t, ctx, sqlDB, swipeID, 0)
	requireSwipeDeleteRules(t, ctx, sqlDB, "c")
	requireColumnNullableState(t, ctx, sqlDB, "swipe_records", "card_id", "NO")
	requireColumnNullableState(t, ctx, sqlDB, "swipe_records", "cardgroup_id", "NO")

	require.NoError(t, m.Migrate(keepHistory))
	requireSwipeDeleteRules(t, ctx, sqlDB, "n")
	requireColumnNullable(t, ctx, sqlDB, "swipe_records", "card_id")
	requireColumnNullable(t, ctx, sqlDB, "swipe_records", "cardgroup_id")
}
