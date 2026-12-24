package database_test

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"backend/internal/database"
)

var seedUpdatedAt = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

// Parallel execution would race other tests because migrations change global suite state.
func TestResetLegacyNewCardRatio_DownUpRoundtrip(t *testing.T) {
	const (
		beforeReset uint = 20260927000001
		afterReset  uint = 20260927000002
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

	type seeded struct {
		userID   string
		num, den int
		reset    bool
	}
	rows := []seeded{
		{num: 4, den: 5, reset: true},
		{num: 8, den: 10, reset: true},
		{num: 16, den: 20, reset: true},
		{num: 1, den: 5},
		{num: 3, den: 5},
		{num: 3, den: 4},
		{num: 1, den: 2},
	}
	for i := range rows {
		rows[i].userID = seedRatioRow(t, ctx, sqlDB, rows[i].num, rows[i].den)
	}

	m, err := database.NewMigrateInstanceForTest(testDSN)
	if err != nil {
		t.Fatalf("NewMigrateInstanceForTest: %v", err)
	}
	defer func() {
		if srcErr, dbErr := m.Close(); srcErr != nil || dbErr != nil {
			t.Logf("migrate close: src_err=%v db_err=%v", srcErr, dbErr)
		}
	}()

	if err := m.Migrate(beforeReset); err != nil {
		t.Fatalf("migrate to version %d: %v", beforeReset, err)
	}
	for _, r := range rows {
		requireStoredRatio(t, ctx, sqlDB, r.userID, r.num, r.den, true)
	}

	if err := m.Migrate(afterReset); err != nil {
		t.Fatalf("migrate to version %d: %v", afterReset, err)
	}
	for _, r := range rows {
		if r.reset {
			requireStoredRatio(t, ctx, sqlDB, r.userID, 1, 5, false)
			continue
		}
		requireStoredRatio(t, ctx, sqlDB, r.userID, r.num, r.den, true)
	}

	requireDefaultRatio(t, ctx, sqlDB, 1, 5)
}

// Parallel execution would race other tests because migrations change global suite state.
func TestResetLegacyNewCardRatio_RewritesLegacyUnreducedRow(t *testing.T) {
	const beforeTightenCheck uint = 20260727000000

	ctx := context.Background()
	db := openMigratedDB(t)
	defer db.Close()
	t.Cleanup(func() {
		if err := database.Migrate(testDSN); err != nil {
			t.Errorf("restore latest migration: %v", err)
		}
	})

	sqlDB := sqlDBForTest(t, db)

	m, err := database.NewMigrateInstanceForTest(testDSN)
	if err != nil {
		t.Fatalf("NewMigrateInstanceForTest: %v", err)
	}
	defer func() {
		if srcErr, dbErr := m.Close(); srcErr != nil || dbErr != nil {
			t.Logf("migrate close: src_err=%v db_err=%v", srcErr, dbErr)
		}
	}()

	// The looser CHECK is needed to seed these legacy ratios.
	if err := m.Migrate(beforeTightenCheck); err != nil {
		t.Fatalf("migrate to version %d: %v", beforeTightenCheck, err)
	}

	legacy12of15 := seedRatioRow(t, ctx, sqlDB, 12, 15)
	legacy40of50 := seedRatioRow(t, ctx, sqlDB, 40, 50)
	control19of20 := seedRatioRow(t, ctx, sqlDB, 19, 20)

	if err := database.Migrate(testDSN); err != nil {
		t.Fatalf("migrate up to latest: %v", err)
	}

	requireStoredRatio(t, ctx, sqlDB, legacy12of15, 1, 5, false)
	requireStoredRatio(t, ctx, sqlDB, legacy40of50, 1, 5, false)
	requireStoredRatio(t, ctx, sqlDB, control19of20, 19, 20, true)
}

func seedRatioRow(t *testing.T, ctx context.Context, sqlDB *sql.DB, num, den int) string {
	t.Helper()
	userID := insertRLSAuthUser(t, ctx, sqlDB)
	if _, err := sqlDB.ExecContext(ctx, `
		INSERT INTO public.user_preferences (user_id, new_card_ratio_num, new_card_ratio_den, updated_at)
		VALUES ($1, $2, $3, $4)
	`, userID, num, den, seedUpdatedAt); err != nil {
		t.Fatalf("seed user_preferences %d/%d: %v", num, den, err)
	}
	return userID
}

func requireStoredRatio(t *testing.T, ctx context.Context, sqlDB *sql.DB, userID string, wantNum, wantDen int, wantUpdatedAtSentinel bool) {
	t.Helper()
	var gotNum, gotDen int
	var updatedAt time.Time
	if err := sqlDB.QueryRowContext(ctx, `
		SELECT new_card_ratio_num, new_card_ratio_den, updated_at
		FROM public.user_preferences
		WHERE user_id = $1
	`, userID).Scan(&gotNum, &gotDen, &updatedAt); err != nil {
		t.Fatalf("read user_preferences %s: %v", userID, err)
	}
	if gotNum != wantNum || gotDen != wantDen {
		t.Fatalf("stored ratio for %s: got %d/%d, want %d/%d", userID, gotNum, gotDen, wantNum, wantDen)
	}
	if wantUpdatedAtSentinel && !updatedAt.Equal(seedUpdatedAt) {
		t.Fatalf("updated_at for %s: got %s, want the untouched sentinel %s", userID, updatedAt, seedUpdatedAt)
	}
	if !wantUpdatedAtSentinel && !updatedAt.After(seedUpdatedAt) {
		t.Fatalf("updated_at for %s: got %s, want later than the sentinel %s", userID, updatedAt, seedUpdatedAt)
	}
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
