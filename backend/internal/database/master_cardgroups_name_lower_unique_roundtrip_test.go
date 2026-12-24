package database_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"

	"backend/internal/database"
)

const masterNameIndex = "uq_master_cardgroups_name_lower"

// Migrations change global suite state, so this test must run serially.
func TestMasterCardgroupsNameLowerUnique_DownUpRoundtrip(t *testing.T) {
	const (
		beforeIndex uint = 20261224000001
		afterIndex  uint = 20261225000001
	)

	const want = "CREATE UNIQUE INDEX uq_master_cardgroups_name_lower ON public.master_cardgroups USING btree (lower(name))"

	ctx := context.Background()
	db := openMigratedDB(t)
	defer db.Close()
	t.Cleanup(func() {
		if err := database.Migrate(testDSN); err != nil {
			t.Errorf("restore latest migration: %v", err)
		}
	})

	sqlDB := sqlDBForTest(t, db)
	requireMasterNameIndex(t, ctx, sqlDB, "HEAD", want)

	m, err := database.NewMigrateInstanceForTest(testDSN)
	if err != nil {
		t.Fatalf("NewMigrateInstanceForTest: %v", err)
	}
	defer func() {
		if srcErr, dbErr := m.Close(); srcErr != nil || dbErr != nil {
			t.Logf("migrate close: src_err=%v db_err=%v", srcErr, dbErr)
		}
	}()

	if err := m.Migrate(beforeIndex); err != nil {
		t.Fatalf("migrate to version %d: %v", beforeIndex, err)
	}
	requireMasterNameIndex(t, ctx, sqlDB, fmt.Sprint(beforeIndex), "")
	if err := m.Migrate(afterIndex); err != nil {
		t.Fatalf("migrate to version %d: %v", afterIndex, err)
	}
	requireMasterNameIndex(t, ctx, sqlDB, fmt.Sprint(afterIndex), want)
}

func requireMasterNameIndex(t *testing.T, ctx context.Context, sqlDB *sql.DB, at, want string) {
	t.Helper()
	var got string
	err := sqlDB.QueryRowContext(ctx, `SELECT indexdef FROM pg_indexes
		WHERE schemaname = 'public' AND tablename = 'master_cardgroups' AND indexname = $1`, masterNameIndex).Scan(&got)
	if want == "" && errors.Is(err, sql.ErrNoRows) {
		return
	}
	if err != nil {
		t.Fatalf("query %s at %s: %v", masterNameIndex, at, err)
	}
	if got != want {
		t.Fatalf("%s at %s = %q, want %q", masterNameIndex, at, got, want)
	}
}

func TestMasterCardgroupsNameLowerUnique_RejectsCaseVariant(t *testing.T) {
	ctx := context.Background()
	db := openMigratedDB(t)
	defer db.Close()
	sqlDB := sqlDBForTest(t, db)
	const insert = `INSERT INTO public.master_cardgroups (name) VALUES ($1)`
	suffix := uuid.NewString()
	if _, err := sqlDB.ExecContext(ctx, insert, "Deck "+suffix); err != nil {
		t.Fatalf("insert master cardgroup: %v", err)
	}
	_, err := sqlDB.ExecContext(ctx, insert, "DECK "+suffix)
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "23505" || pgErr.ConstraintName != masterNameIndex {
		t.Fatalf("insert case variant: got %v, want 23505 on %s", err, masterNameIndex)
	}
}
