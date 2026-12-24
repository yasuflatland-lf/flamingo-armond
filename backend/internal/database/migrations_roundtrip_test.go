package database_test

import (
	"context"
	"database/sql"
	"net/url"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"backend/internal/database"
	"backend/internal/database/testsupport"
)

type schemaSnapshot map[string]string

var knownDownDeviations = map[uint]map[string]string{
	20260603090200: {
		"privilege function public.is_admin(uuid) anon": "Down restores a Supabase grant absent from the test database.",
	},
	20260802000000: {
		"constraint public.user_preferences.user_preferences_new_card_ratio_check": "Down restores the looser check as NOT VALID.",
	},
}

func TestMigrations_EveryVersionRoundTrips(t *testing.T) {
	versions, err := database.MigrationVersionsForTest()
	require.NoError(t, err)
	for v := range knownDownDeviations {
		require.Contains(t, versions, v, "unknown down deviation version %d", v)
	}

	ctx := t.Context()
	dsn, err := url.Parse(testDSN)
	require.NoError(t, err)
	admin, err := sql.Open("pgx", testDSN)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, admin.Close()) })

	name := "roundtrip_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	_, err = admin.ExecContext(ctx, "CREATE DATABASE "+name)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, err := admin.Exec("DROP DATABASE " + name + " WITH (FORCE)")
		require.NoError(t, err)
	})

	dsn.Path = "/" + name
	require.NoError(t, testsupport.BootstrapAuthSchema(ctx, dsn.String()))
	sqlDB, err := sql.Open("pgx", dsn.String())
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, sqlDB.Close()) })
	m, err := database.NewMigrateInstanceForTest(dsn.String())
	require.NoError(t, err)
	t.Cleanup(func() {
		if srcErr, dbErr := m.Close(); srcErr != nil || dbErr != nil {
			t.Errorf("close migrate: src_err=%v db_err=%v", srcErr, dbErr)
		}
	})

	prev := snapshotSchema(t, ctx, sqlDB)
	for i, v := range versions {
		require.NoError(t, m.Migrate(v), "up %d", v)
		at := snapshotSchema(t, ctx, sqlDB)
		if i == 0 {
			require.NoError(t, m.Down(), "down %d", v)
		} else {
			require.NoError(t, m.Migrate(versions[i-1]), "down %d", v)
		}
		down := snapshotSchema(t, ctx, sqlDB)
		for key, reason := range knownDownDeviations[v] {
			before, existed := prev[key]
			after, exists := down[key]
			if existed == exists && before == after {
				t.Errorf("version %d stale down deviation %q: %s", v, key, reason)
			}
			delete(prev, key)
			delete(down, key)
		}
		if diff := cmp.Diff(prev, down); diff != "" {
			t.Errorf("version %d down (-prev +down):\n%s", v, diff)
		}

		require.NoError(t, m.Migrate(v), "reapply %d", v)
		again := snapshotSchema(t, ctx, sqlDB)
		if diff := cmp.Diff(at, again); diff != "" {
			t.Errorf("version %d reapply (-at +again):\n%s", v, diff)
		}
		prev = at
	}

	kinds := map[string]bool{}
	for key := range prev {
		kind, _, _ := strings.Cut(key, " ")
		kinds[kind] = true
	}
	for _, kind := range []string{"table", "column", "constraint", "index", "trigger", "function", "policy", "privilege"} {
		require.True(t, kinds[kind], "missing %s in final schema", kind)
	}
}

func snapshotSchema(t *testing.T, ctx context.Context, sqlDB *sql.DB) schemaSnapshot {
	t.Helper()
	tx, err := sqlDB.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	require.NoError(t, err)
	defer tx.Rollback()
	// Keep regprocedure signatures schema-qualified even for public functions.
	_, err = tx.ExecContext(ctx, "SET LOCAL search_path = pg_catalog")
	require.NoError(t, err)
	rows, err := tx.QueryContext(ctx, `
		WITH ext AS (
			SELECT classid, objid FROM pg_depend WHERE deptype = 'e'
		), schemas AS (
			SELECT oid, nspname FROM pg_namespace
			WHERE nspname IN ('public', 'private')
			  AND ('pg_namespace'::regclass, oid) NOT IN (SELECT * FROM ext)
		), tables AS (
			SELECT c.oid, c.relnamespace, n.nspname, c.relname, n.nspname || '.' || c.relname AS name,
			       c.relrowsecurity, c.relforcerowsecurity
			FROM pg_class c JOIN schemas n ON n.oid = c.relnamespace
			WHERE c.relkind IN ('r', 'p')
			  AND ('pg_class'::regclass, c.oid) NOT IN (SELECT * FROM ext)
		), funcs AS (
			SELECT p.oid, p.oid::regprocedure::text AS signature
			FROM pg_proc p JOIN schemas n ON n.oid = p.pronamespace
			WHERE p.prokind IN ('f', 'p', 'w')
			  AND ('pg_proc'::regclass, p.oid) NOT IN (SELECT * FROM ext)
		), api AS (
			SELECT oid, rolname FROM pg_roles WHERE rolname IN ('anon', 'authenticated')
		)
		SELECT 'table ' || name, json_build_array(relrowsecurity, relforcerowsecurity)::text
		FROM tables
		UNION ALL
		SELECT 'column ' || t.name || '.' || a.attname,
		       json_build_array(format_type(a.atttypid, a.atttypmod), a.attnotnull,
		                        pg_get_expr(d.adbin, d.adrelid))::text
		FROM tables t JOIN pg_attribute a ON a.attrelid = t.oid
		LEFT JOIN pg_attrdef d ON d.adrelid = t.oid AND d.adnum = a.attnum
		WHERE a.attnum > 0 AND NOT a.attisdropped
		UNION ALL
		SELECT 'constraint ' || t.name || '.' || c.conname,
		       json_build_array(pg_get_constraintdef(c.oid), c.convalidated)::text
		FROM tables t JOIN pg_constraint c ON c.conrelid = t.oid
		WHERE c.contype <> 'n' AND ('pg_constraint'::regclass, c.oid) NOT IN (SELECT * FROM ext)
		UNION ALL
		SELECT 'index ' || i.schemaname || '.' || i.indexname, i.indexdef
		FROM tables t JOIN pg_indexes i ON i.schemaname = t.nspname AND i.tablename = t.relname
		JOIN pg_class c ON c.relname = i.indexname AND c.relnamespace = t.relnamespace
		WHERE ('pg_class'::regclass, c.oid) NOT IN (SELECT * FROM ext)
		UNION ALL
		SELECT 'trigger ' || t.name || '.' || g.tgname, pg_get_triggerdef(g.oid)
		FROM tables t JOIN pg_trigger g ON g.tgrelid = t.oid
		WHERE NOT g.tgisinternal AND ('pg_trigger'::regclass, g.oid) NOT IN (SELECT * FROM ext)
		UNION ALL
		SELECT 'function ' || signature, pg_get_functiondef(oid) FROM funcs
		UNION ALL
		SELECT 'policy ' || t.name || '.' || p.polname,
		       json_build_array(p.polcmd, ARRAY(SELECT r::regrole::text FROM unnest(p.polroles) r ORDER BY 1),
		                        pg_get_expr(p.polqual, t.oid), pg_get_expr(p.polwithcheck, t.oid),
		                        p.polpermissive)::text
		FROM tables t JOIN pg_policy p ON p.polrelid = t.oid
		WHERE ('pg_policy'::regclass, p.oid) NOT IN (SELECT * FROM ext)
		UNION ALL
		SELECT 'privilege table ' || t.name || ' ' || a.rolname,
		       ARRAY(SELECT priv FROM unnest(ARRAY['SELECT','INSERT','UPDATE','DELETE','TRUNCATE'])
		             WITH ORDINALITY AS perms(priv, pos)
		             WHERE has_table_privilege(a.oid, t.oid, priv) ORDER BY pos)::text
		FROM tables t CROSS JOIN api a
		UNION ALL
		SELECT 'privilege function ' || f.signature || ' ' || a.rolname,
		       has_function_privilege(a.oid, f.oid, 'EXECUTE')::text
		FROM funcs f CROSS JOIN api a
		UNION ALL
		SELECT 'privilege schema ' || n.nspname || ' ' || a.rolname,
		       has_schema_privilege(a.oid, n.oid, 'USAGE')::text
		FROM schemas n CROSS JOIN api a
		UNION ALL
		SELECT 'default privilege ' || n.nspname || ' ' || a.rolname,
		       ARRAY(SELECT format('%s:%s:%s', d.defaclobjtype, x.privilege_type, x.is_grantable)
		             FROM pg_default_acl d CROSS JOIN LATERAL aclexplode(d.defaclacl) x
		             WHERE d.defaclnamespace = n.oid AND x.grantee = a.oid ORDER BY 1)::text
		FROM schemas n CROSS JOIN api a
	`)
	require.NoError(t, err)
	defer rows.Close()
	snapshot := schemaSnapshot{}
	for rows.Next() {
		var key, value string
		require.NoError(t, rows.Scan(&key, &value))
		snapshot[key] = value
	}
	require.NoError(t, rows.Err())
	return snapshot
}
