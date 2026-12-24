package database_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
)

const cardsListIndex = "idx_cards_cardgroup_batch_order"

func TestCardsOrderIndexes_QueryPlan(t *testing.T) {
	db := openMigratedDB(t)
	defer db.Close()
	requireCardsListPlan(t, t.Context(), sqlDBForTest(t, db))
}

func requireCardsListPlan(t *testing.T, ctx context.Context, sqlDB *sql.DB) {
	t.Helper()
	// Scope the planner settings to these queries on the near-empty test table.
	tx, err := sqlDB.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("begin plan check: %v", err)
	}
	defer tx.Rollback()
	for _, stmt := range []string{`SET LOCAL enable_seqscan = off`, `SET LOCAL enable_sort = off`} {
		if _, err := tx.ExecContext(ctx, stmt); err != nil {
			t.Fatalf("%s: %v", stmt, err)
		}
	}

	// Keep these pages without search in sync with FindPageByCardgroup and repository.CardBatchOrder.
	const query = `EXPLAIN (FORMAT JSON)
		SELECT * FROM public.cards WHERE cards.cardgroup_id = $1`
	const order = ` ORDER BY cards.created_at DESC, cards.position ASC, cards.id ASC LIMIT 21`
	const after = ` AND (cards.created_at <= $2 AND
		(cards.created_at < $3 OR cards.position > $4 OR (cards.position = $5 AND cards.id > $6)))`
	groupID := uuid.NewString()
	checkCardsListPlan(t, ctx, tx, query+order, groupID)
	createdAt := time.Now().UTC()
	checkCardsListPlan(t, ctx, tx, query+after+order, groupID, createdAt, createdAt, 4, 4, uuid.NewString())
}

func checkCardsListPlan(t *testing.T, ctx context.Context, tx *sql.Tx, query string, args ...any) {
	t.Helper()
	var raw string
	if err := tx.QueryRowContext(ctx, query, args...).Scan(&raw); err != nil {
		t.Fatalf("explain query for %s: %v", cardsListIndex, err)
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
	plan := plans[0].Plan
	if got := plan.indexScans(); !slices.Contains(got, cardsListIndex) {
		t.Fatalf("index scans = %q, want one on %q", got, cardsListIndex)
	}
	if types := plan.nodeTypes(); slices.Contains(types, "Sort") || slices.Contains(types, "Incremental Sort") {
		t.Fatalf("plan for %s has node types %q, want no sort", cardsListIndex, types)
	}
}
