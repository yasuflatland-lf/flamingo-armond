package database_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	"gorm.io/gorm"

	"backend/internal/database"
	"backend/internal/database/testsupport"
)

var testDSN string

func TestMain(m *testing.M) {
	os.Exit(runTests(m))
}

func runTests(m *testing.M) int {
	ctx := context.Background()
	container, err := tcpostgres.Run(ctx,
		"postgres:17-alpine",
		tcpostgres.WithDatabase("flamingo_test"),
		tcpostgres.WithUsername("test"),
		tcpostgres.WithPassword("test"),
		// On macOS/Windows, the default wait races PostgreSQL's init-time restart and causes "connection reset by peer".
		tcpostgres.BasicWaitStrategies(),
	)
	if err != nil {
		fmt.Fprintf(os.Stderr, "testcontainer postgres run: %v\n", err)
		return 1
	}
	defer func() {
		if err := testcontainers.TerminateContainer(container); err != nil {
			fmt.Fprintf(os.Stderr, "terminate container: %v\n", err)
		}
	}()

	dsn, err := container.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		fmt.Fprintf(os.Stderr, "connection string: %v\n", err)
		return 1
	}
	if err := testsupport.BootstrapAuthSchema(ctx, dsn); err != nil {
		fmt.Fprintf(os.Stderr, "bootstrap auth schema: %v\n", err)
		return 1
	}
	testDSN = dsn
	return m.Run()
}

func TestOpenAndPing(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, database.Config{URL: testDSN})
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer db.Close()
	if db.Pool == nil {
		t.Fatal("Pool is nil")
	}
	if db.GORM == nil {
		t.Fatal("GORM is nil")
	}
	if err := db.Pool.Ping(ctx); err != nil {
		t.Fatalf("Ping: %v", err)
	}
}

func TestOpen_AppliesPoolSettings(t *testing.T) {
	cfg := database.Config{
		URL:             testDSN,
		MaxConns:        7,
		MinConns:        2,
		MaxConnLifetime: 11 * time.Minute,
		MaxConnIdleTime: 3 * time.Minute,
	}
	db, err := database.Open(t.Context(), cfg)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer db.Close()

	got := db.Pool.Config()
	if got.MaxConns != cfg.MaxConns {
		t.Errorf("MaxConns: got %d, want %d", got.MaxConns, cfg.MaxConns)
	}
	if got.MinConns != cfg.MinConns {
		t.Errorf("MinConns: got %d, want %d", got.MinConns, cfg.MinConns)
	}
	if got.MaxConnLifetime != cfg.MaxConnLifetime {
		t.Errorf("MaxConnLifetime: got %s, want %s", got.MaxConnLifetime, cfg.MaxConnLifetime)
	}
	if got.MaxConnIdleTime != cfg.MaxConnIdleTime {
		t.Errorf("MaxConnIdleTime: got %s, want %s", got.MaxConnIdleTime, cfg.MaxConnIdleTime)
	}
}

type transactionProbe struct {
	ID int
}

func TestOpen_SingleWriteRunsWithoutImplicitTransaction(t *testing.T) {
	db, err := database.Open(t.Context(), database.Config{URL: testDSN})
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer db.Close()

	var called, inTx bool
	err = db.GORM.Callback().Create().Before("gorm:create").Register("test:inspect_pool", func(tx *gorm.DB) {
		called = true
		_, inTx = tx.Statement.ConnPool.(gorm.TxCommitter)
	})
	if err != nil {
		t.Fatalf("register callback: %v", err)
	}
	if err := db.GORM.Session(&gorm.Session{DryRun: true}).Create(&transactionProbe{ID: 1}).Error; err != nil {
		t.Fatalf("dry-run Create: %v", err)
	}
	if !called {
		t.Fatal("create callback did not run")
	}
	if inTx {
		t.Fatal("single write ran inside an implicit transaction")
	}
}

func TestOpen_ExplicitTransactionStillRollsBack(t *testing.T) {
	db, err := database.Open(t.Context(), database.Config{URL: testDSN})
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer db.Close()

	if err := db.GORM.Migrator().CreateTable(&transactionProbe{}); err != nil {
		t.Fatalf("create probe table: %v", err)
	}
	defer func() {
		if err := db.GORM.Migrator().DropTable(&transactionProbe{}); err != nil {
			t.Errorf("drop probe table: %v", err)
		}
	}()

	rollback := errors.New("force rollback")
	err = db.GORM.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&transactionProbe{ID: 1}).Error; err != nil {
			return err
		}
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatalf("Transaction returned %v, want %v", err, rollback)
	}
	var count int64
	if err := db.GORM.Model(&transactionProbe{}).Count(&count).Error; err != nil {
		t.Fatalf("count rows: %v", err)
	}
	if count != 0 {
		t.Fatalf("got %d rows after rollback, want 0", count)
	}
}

func TestCloseIsIdempotent(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, database.Config{URL: testDSN})
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	db.Close()

	var nilDB *database.DB
	nilDB.Close()
}

func TestOpenInvalidDSN(t *testing.T) {
	ctx := context.Background()
	if _, err := database.Open(ctx, database.Config{URL: "not-a-valid-dsn://???"}); err == nil {
		t.Fatal("expected error for bogus DSN, got nil")
	}
}

func TestMigrateIdempotent(t *testing.T) {
	if err := database.Migrate(testDSN); err != nil {
		t.Fatalf("first Migrate: %v", err)
	}
	if err := database.Migrate(testDSN); err != nil {
		t.Fatalf("second Migrate (expected no-op): %v", err)
	}
}

func TestOpen_RespectsCanceledContext(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := database.Open(ctx, database.Config{URL: testDSN})
	if err == nil {
		t.Fatal("expected error when ctx is canceled before Open, got nil")
	}
}

func TestMigrations_AllPublicTablesHaveRLSEnabled(t *testing.T) {
	ctx := context.Background()
	db := openMigratedDB(t)
	defer db.Close()

	sqlDB := sqlDBForTest(t, db)

	// Deny-all RLS on schema_migrations prevents PostgREST access (migration 20260603090000_enable_rls_schema_migrations).
	rows, err := sqlDB.QueryContext(ctx, `
		SELECT c.relname, c.relrowsecurity
		FROM pg_class c
		JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname = 'public'
		  AND c.relkind = 'r'
	`)
	if err != nil {
		t.Fatalf("query pg_class for public tables: %v", err)
	}
	defer rows.Close()

	var total int
	var offenders []string
	for rows.Next() {
		var name string
		var rlsEnabled bool
		if err := rows.Scan(&name, &rlsEnabled); err != nil {
			t.Fatalf("scan row: %v", err)
		}
		total++
		if !rlsEnabled {
			offenders = append(offenders, name)
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate rows: %v", err)
	}

	if total == 0 {
		t.Fatal("no public tables found after migration (query may be broken)")
	}
	if len(offenders) > 0 {
		t.Fatalf("RLS not enabled on public tables: %s", strings.Join(offenders, ", "))
	}
}

func TestConvertSchemeForMigrate(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{"postgres scheme", "postgres://u:p@h:5432/db", "pgx5://u:p@h:5432/db"},
		{"postgresql scheme", "postgresql://u:p@h:5432/db", "pgx5://u:p@h:5432/db"},
		{"already pgx5", "pgx5://u:p@h/db", "pgx5://u:p@h/db"},
		{"query string preserved", "postgres://u:p@h/db?sslmode=disable", "pgx5://u:p@h/db?sslmode=disable"},
		{"ipv6 host preserved", "postgresql://u:p@[::1]:5432/db", "pgx5://u:p@[::1]:5432/db"},
		{"unknown scheme untouched", "mysql://x", "mysql://x"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := database.ConvertSchemeForMigrateForTest(tc.in)
			if got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}
