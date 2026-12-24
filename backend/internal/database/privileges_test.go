package database_test

import (
	"context"
	"database/sql"
	"strings"
	"testing"
)

var (
	apiRoles           = []string{"anon", "authenticated"}
	apiTablePrivileges = []string{"INSERT", "UPDATE", "DELETE", "TRUNCATE", "SELECT"}
)

// Column-level grants such as UPDATE (version) are invisible to has_table_privilege.
func requireAPIWritePrivileges(t *testing.T, ctx context.Context, sqlDB *sql.DB, writesWant bool) {
	t.Helper()
	rows, err := sqlDB.QueryContext(ctx, `
		SELECT c.relname
		FROM pg_class c
		JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname = 'public' AND c.relkind IN ('r', 'p')
		ORDER BY c.relname
	`)
	if err != nil {
		t.Fatalf("query public tables: %v", err)
	}
	defer rows.Close()
	var tables []string
	for rows.Next() {
		var table string
		if err := rows.Scan(&table); err != nil {
			t.Fatalf("scan public table: %v", err)
		}
		tables = append(tables, table)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate public tables: %v", err)
	}
	if len(tables) < 12 {
		t.Fatalf("found %d public tables, want at least 12", len(tables))
	}

	var offenders []string
	for _, table := range tables {
		for _, role := range apiRoles {
			for _, privilege := range apiTablePrivileges {
				query := `SELECT has_table_privilege($1, 'public.' || quote_ident($2), $3)`
				if privilege == "INSERT" || privilege == "UPDATE" {
					query = `SELECT has_any_column_privilege($1, 'public.' || quote_ident($2), $3)`
				}
				var granted bool
				if err := sqlDB.QueryRowContext(ctx, query, role, table, privilege).Scan(&granted); err != nil {
					t.Fatalf("query %s:%s:%s: %v", role, table, privilege, err)
				}
				want := table != "schema_migrations" && (privilege == "SELECT" || writesWant)
				if granted != want {
					offenders = append(offenders, role+":"+table+":"+privilege)
				}
			}
		}
	}
	if len(offenders) > 0 {
		t.Fatalf("unexpected API table privileges (writes want %t): %s", writesWant, strings.Join(offenders, ", "))
	}
}

func requireDefaultAPIWritePrivileges(t *testing.T, ctx context.Context, sqlDB *sql.DB, writesWant bool) {
	t.Helper()
	tx, err := sqlDB.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("begin default privilege probe: %v", err)
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `CREATE TABLE public.default_privilege_probe (id int)`); err != nil {
		t.Fatalf("create default privilege probe: %v", err)
	}
	for _, role := range apiRoles {
		for _, privilege := range apiTablePrivileges {
			var granted bool
			if err := tx.QueryRowContext(ctx,
				`SELECT has_table_privilege($1, 'public.default_privilege_probe', $2)`,
				role, privilege).Scan(&granted); err != nil {
				t.Fatalf("query default privilege %s:%s: %v", role, privilege, err)
			}
			if want := privilege == "SELECT" || writesWant; granted != want {
				t.Errorf("default privilege %s:%s: got %t, want %t", role, privilege, granted, want)
			}
		}
	}
}

func TestMigrations_APIRolesHaveNoWritePrivilegeOnPublicTables(t *testing.T) {
	db := openMigratedDB(t)
	defer db.Close()
	requireAPIWritePrivileges(t, context.Background(), sqlDBForTest(t, db), false)
}

func TestMigrations_DefaultPrivilegesWithholdWritesFromAPIRoles(t *testing.T) {
	db := openMigratedDB(t)
	defer db.Close()
	requireDefaultAPIWritePrivileges(t, context.Background(), sqlDBForTest(t, db), false)
}
