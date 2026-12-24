package database_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"
	"testing"

	"github.com/google/uuid"
)

const cardgroupsOwnerUpdatedAtIndex = "idx_cardgroups_owner_updated_at_id"

func TestCardgroupsOwnerUpdatedAtIndex_QueryPlan(t *testing.T) {
	db := openMigratedDB(t)
	defer db.Close()
	requireCardgroupsPageIsIndexOrdered(t, t.Context(), sqlDBForTest(t, db))
}

// Keep the SQL in cardgroupsPagePlan in sync with repository.CardgroupPageOrder.
func requireCardgroupsPageIsIndexOrdered(t *testing.T, ctx context.Context, sqlDB *sql.DB) {
	t.Helper()
	for _, dir := range []string{"DESC", "ASC"} {
		plan := cardgroupsPagePlan(t, ctx, sqlDB, dir)
		if got := plan.indexScans(); !slices.Contains(got, cardgroupsOwnerUpdatedAtIndex) {
			t.Fatalf("%s page index scans = %q, want one on %q", dir, got, cardgroupsOwnerUpdatedAtIndex)
		}
		if types := plan.nodeTypes(); slices.Contains(types, "Sort") || slices.Contains(types, "Incremental Sort") {
			t.Fatalf("%s page plan node types = %q, want no sort", dir, types)
		}
	}
}

func (n explainNode) nodeTypes() []string {
	types := []string{n.NodeType}
	for _, child := range n.Plans {
		types = append(types, child.nodeTypes()...)
	}
	return types
}

func cardgroupsPagePlan(t *testing.T, ctx context.Context, sqlDB *sql.DB, dir string) explainNode {
	t.Helper()
	// SET is session-scoped, so pin the connection.
	conn, err := sqlDB.Conn(ctx)
	if err != nil {
		t.Fatalf("pin connection: %v", err)
	}
	defer conn.Close()

	// On the near-empty table, sequential or bitmap scans plus Sort would hide whether an index-ordered path exists.
	// Disabling enable_sort only penalizes Sort nodes, so an unavoidable Sort still appears.
	for _, stmt := range []string{`SET enable_seqscan = off`, `SET enable_sort = off`} {
		if _, err := conn.ExecContext(ctx, stmt); err != nil {
			t.Fatalf("%s: %v", stmt, err)
		}
	}
	// ORDER BY directions cannot be bound as SQL parameters.
	query := fmt.Sprintf(`EXPLAIN (FORMAT JSON)
		SELECT * FROM public.cardgroups WHERE owner_id = $1
		ORDER BY updated_at %[1]s, id %[1]s LIMIT 21`, dir)
	var raw string
	if err := conn.QueryRowContext(ctx, query, uuid.NewString()).Scan(&raw); err != nil {
		t.Fatalf("explain %s cardgroups page: %v", dir, err)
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
	return plans[0].Plan
}
