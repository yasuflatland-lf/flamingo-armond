package database_test

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"backend/internal/database"
	"backend/internal/domain"
)

func TestNewCardRatioCheck_AgreesWithDomainRule(t *testing.T) {
	ctx := t.Context()
	db := openMigratedDB(t)
	defer db.Close()
	sqlDB := sqlDBForTest(t, db)

	acceptedBoth := false
	for num := -1; num <= 25; num++ {
		for den := -1; den <= 25; den++ {
			ratio, parseErr := domain.ParseNewCardRatio(num, den)
			err := insertRatioPref(t, ctx, sqlDB, num, den)
			if err == nil {
				if parseErr != nil {
					t.Errorf("database accepted %d/%d but domain rejected it: %v", num, den, parseErr)
					continue
				}
				acceptedBoth = true
			} else {
				var pgErr *pgconn.PgError
				if !errors.As(err, &pgErr) {
					t.Fatalf("insert %d/%d: %v", num, den, err)
				}
				ratioCheck := pgErr.Code == "23514" && strings.Contains(pgErr.ConstraintName, "new_card_ratio")
				// PostgreSQL may evaluate the divisibility check before rejecting a zero denominator.
				divisionByZero := den == 0 && pgErr.Code == "22012"
				if !ratioCheck && !divisionByZero {
					t.Fatalf("unexpected insert error for %d/%d: %v", num, den, err)
				}
			}
			if parseErr == nil {
				requireRatioAccepted(t, ctx, sqlDB, ratio.Numerator(), ratio.Denominator())
			}
		}
	}
	if !acceptedBoth {
		t.Fatal("no raw ratio was accepted by both the database and domain")
	}
}

// Parallel execution would race other tests because migrations change global suite state.
func TestNewCardRatioCheckDownUpRoundtrip(t *testing.T) {
	const (
		beforeTightenCheck uint = 20260727000000
		afterTightenCheck  uint = 20260802000000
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

	m, err := database.NewMigrateInstanceForTest(testDSN)
	if err != nil {
		t.Fatalf("NewMigrateInstanceForTest: %v", err)
	}
	defer func() {
		if srcErr, dbErr := m.Close(); srcErr != nil || dbErr != nil {
			t.Logf("migrate close: src_err=%v db_err=%v", srcErr, dbErr)
		}
	}()

	if err := m.Migrate(beforeTightenCheck); err != nil {
		t.Fatalf("migrate to version %d: %v", beforeTightenCheck, err)
	}
	requireRatioAccepted(t, ctx, sqlDB, 1, 3)
	requireRatioAccepted(t, ctx, sqlDB, 19, 20)
	requireRatioAccepted(t, ctx, sqlDB, 20, 21)
	requireRatioRejected(t, ctx, sqlDB, 1, 101)

	if err := m.Migrate(afterTightenCheck); err != nil {
		t.Fatalf("migrate to version %d: %v", afterTightenCheck, err)
	}
	requireRatioRejected(t, ctx, sqlDB, 1, 3)
	requireRatioRejected(t, ctx, sqlDB, 20, 21)
	requireRatioAccepted(t, ctx, sqlDB, 4, 5)
}

// A new user per call avoids ON CONFLICT interference in the PK-keyed 1:1 table.
func insertRatioPref(t *testing.T, ctx context.Context, sqlDB *sql.DB, num, den int) error {
	t.Helper()
	userID := insertRLSAuthUser(t, ctx, sqlDB)
	_, err := sqlDB.ExecContext(ctx, `
		INSERT INTO public.user_preferences (user_id, new_card_ratio_num, new_card_ratio_den)
		VALUES ($1, $2, $3)
	`, userID, num, den)
	return err
}

func requireRatioAccepted(t *testing.T, ctx context.Context, sqlDB *sql.DB, num, den int) {
	t.Helper()
	if err := insertRatioPref(t, ctx, sqlDB, num, den); err != nil {
		t.Fatalf("expected %d/%d to satisfy the new-card-ratio CHECK: %v", num, den, err)
	}
}

func requireRatioRejected(t *testing.T, ctx context.Context, sqlDB *sql.DB, num, den int) {
	t.Helper()
	if err := insertRatioPref(t, ctx, sqlDB, num, den); err == nil {
		t.Fatalf("expected %d/%d to violate the new-card-ratio CHECK, got no error", num, den)
	}
}
