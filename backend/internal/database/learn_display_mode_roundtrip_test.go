package database_test

import (
	"context"
	"database/sql"
	"fmt"
	"testing"

	"github.com/google/uuid"

	"backend/internal/database"
)

// Global down/up migrations would race other tests if run in parallel.
func TestLearnDisplayModeDownUpRoundtrip(t *testing.T) {
	const (
		beforeLearnDisplayMode uint = 20260614000000
		afterLearnDisplayMode  uint = 20260615000000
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

	userID := insertLearnDisplayModeUser(t, ctx, sqlDB)

	assertLearnDisplayMode(t, ctx, sqlDB, userID, "flip_to_reveal")

	if _, err := sqlDB.ExecContext(ctx,
		`UPDATE public.user_preferences SET learn_display_mode = 'always_visible' WHERE user_id = $1`,
		userID); err != nil {
		t.Fatalf("update learn_display_mode: %v", err)
	}
	assertLearnDisplayMode(t, ctx, sqlDB, userID, "always_visible")

	m, err := database.NewMigrateInstanceForTest(testDSN)
	if err != nil {
		t.Fatalf("NewMigrateInstanceForTest: %v", err)
	}
	defer func() {
		if srcErr, dbErr := m.Close(); srcErr != nil || dbErr != nil {
			t.Logf("migrate close: src_err=%v db_err=%v", srcErr, dbErr)
		}
	}()

	if err := m.Migrate(beforeLearnDisplayMode); err != nil {
		t.Fatalf("migrate to version %d: %v", beforeLearnDisplayMode, err)
	}

	var count int
	if err := sqlDB.QueryRowContext(ctx,
		`SELECT count(*) FROM public.user_preferences WHERE user_id = $1`, userID,
	).Scan(&count); err != nil {
		t.Fatalf("query user_preferences after down: %v", err)
	}
	if count != 1 {
		t.Fatalf("user_preferences row gone after down migration: got %d rows", count)
	}

	if err := m.Migrate(afterLearnDisplayMode); err != nil {
		t.Fatalf("migrate to version %d: %v", afterLearnDisplayMode, err)
	}

	assertLearnDisplayMode(t, ctx, sqlDB, userID, "flip_to_reveal")
}

func insertLearnDisplayModeUser(t *testing.T, ctx context.Context, sqlDB *sql.DB) string {
	t.Helper()

	userID := uuid.NewString()
	if _, err := sqlDB.ExecContext(ctx,
		`INSERT INTO auth.users (id, email) VALUES ($1, $2)`,
		userID, fmt.Sprintf("%s@test", userID)); err != nil {
		t.Fatalf("insert auth.users: %v", err)
	}
	if _, err := sqlDB.ExecContext(ctx,
		`INSERT INTO public.user_preferences (user_id) VALUES ($1) ON CONFLICT (user_id) DO NOTHING`,
		userID); err != nil {
		t.Fatalf("insert public.user_preferences: %v", err)
	}
	return userID
}

func assertLearnDisplayMode(t *testing.T, ctx context.Context, sqlDB *sql.DB, userID, want string) {
	t.Helper()

	var got string
	if err := sqlDB.QueryRowContext(ctx,
		`SELECT learn_display_mode FROM public.user_preferences WHERE user_id = $1`,
		userID,
	).Scan(&got); err != nil {
		t.Fatalf("query public.user_preferences.learn_display_mode: %v", err)
	}
	if got != want {
		t.Fatalf("learn_display_mode: got %q, want %q", got, want)
	}
}
