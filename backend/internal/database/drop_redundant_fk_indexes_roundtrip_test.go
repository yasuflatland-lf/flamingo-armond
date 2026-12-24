package database_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
)

// Leading FK columns support FK checks and ON DELETE CASCADE.
var coveringFKIndexes = []struct {
	table, fkColumn, name, shape string
	alternates                   []string
}{
	{
		table: "cards", fkColumn: "cardgroup_id", name: "uq_cards_cardgroup_front", shape: "USING btree (cardgroup_id, front)",
		alternates: []string{cardsListIndex},
	},
	{table: "master_cards", fkColumn: "master_cardgroup_id", name: "uq_master_cards_cg_front", shape: "USING btree (master_cardgroup_id, front)"},
}

func TestForeignKeyLookups_UseCoveringIndexes(t *testing.T) {
	db := openMigratedDB(t)
	defer db.Close()
	requireCoveringFKIndexes(t, t.Context(), sqlDBForTest(t, db))
}

func requireCoveringFKIndexes(t *testing.T, ctx context.Context, sqlDB *sql.DB) {
	t.Helper()
	for _, idx := range coveringFKIndexes {
		var indexdef string
		err := sqlDB.QueryRowContext(ctx,
			`SELECT indexdef FROM pg_indexes
			 WHERE schemaname = 'public' AND tablename = $1 AND indexname = $2`,
			idx.table, idx.name,
		).Scan(&indexdef)
		if errors.Is(err, sql.ErrNoRows) {
			t.Fatalf("covering index %q on public.%s is absent, want present", idx.name, idx.table)
		}
		if err != nil {
			t.Fatalf("query pg_indexes for %q: %v", idx.name, err)
		}
		// With sequential scans disabled, the planner can full-scan a btree with a different leading column.
		if !strings.HasSuffix(indexdef, idx.shape) {
			t.Fatalf("covering index %q on public.%s = %q, want shape %q (must lead with %s)",
				idx.name, idx.table, indexdef, idx.shape, idx.fkColumn)
		}
		got := fkLookupIndexScans(t, ctx, sqlDB, idx.table, idx.fkColumn)
		want := append([]string{idx.name}, idx.alternates...)
		if !slices.ContainsFunc(got, func(name string) bool { return slices.Contains(want, name) }) {
			t.Fatalf("public.%s.%s lookup index scans = %q, want one of %q", idx.table, idx.fkColumn, got, want)
		}
	}
}

type explainNode struct {
	NodeType  string        `json:"Node Type"`
	IndexName string        `json:"Index Name"`
	Plans     []explainNode `json:"Plans"`
}

func (n explainNode) indexScans() []string {
	var names []string
	switch n.NodeType {
	case "Index Scan", "Index Only Scan", "Bitmap Index Scan":
		names = append(names, n.IndexName)
	}
	for _, child := range n.Plans {
		names = append(names, child.indexScans()...)
	}
	return names
}

func fkLookupIndexScans(t *testing.T, ctx context.Context, sqlDB *sql.DB, table, fkColumn string) []string {
	t.Helper()
	// SET is session-scoped, so EXPLAIN must use the same connection.
	conn, err := sqlDB.Conn(ctx)
	if err != nil {
		t.Fatalf("pin connection: %v", err)
	}
	defer conn.Close()

	// Sequential scans on a near-empty table can hide whether an index path exists.
	if _, err := conn.ExecContext(ctx, `SET enable_seqscan = off`); err != nil {
		t.Fatalf("disable seq scan: %v", err)
	}
	// SQL identifiers cannot be bound, and both identifiers come from the coveringFKIndexes table.
	query := fmt.Sprintf(`EXPLAIN (FORMAT JSON) SELECT id FROM public.%s WHERE %s = $1`, table, fkColumn)
	var raw string
	if err := conn.QueryRowContext(ctx, query, uuid.NewString()).Scan(&raw); err != nil {
		t.Fatalf("explain public.%s.%s lookup: %v", table, fkColumn, err)
	}

	var plans []struct {
		Plan explainNode `json:"Plan"`
	}
	if err := json.Unmarshal([]byte(raw), &plans); err != nil {
		t.Fatalf("decode explain output %q: %v", raw, err)
	}
	if len(plans) != 1 {
		t.Fatalf("explain returned %d plans, want 1: %q", len(plans), raw)
	}
	return plans[0].Plan.indexScans()
}
