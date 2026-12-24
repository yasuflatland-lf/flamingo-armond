package database_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"backend/internal/database"
)

const (
	cardsListIndex         = "idx_cards_cardgroup_batch_order"
	previousCardsListIndex = "idx_cards_cardgroup_id_id"
)

// Migrations change global suite state, so this test must run serially.
func TestCardsOrderIndexes_DownUpRoundtrip(t *testing.T) {
	const (
		beforeIndex uint = 20261219000001
		afterIndex  uint = 20261227000001
	)

	const want = `CREATE INDEX idx_cards_cardgroup_batch_order ON public.cards USING btree (cardgroup_id, created_at DESC, "position", id)`
	const previous = "CREATE INDEX idx_cards_cardgroup_id_id ON public.cards USING btree (cardgroup_id, id)"

	ctx := context.Background()
	db := openMigratedDB(t)
	defer db.Close()
	t.Cleanup(func() {
		if err := database.Migrate(testDSN); err != nil {
			t.Errorf("restore latest migration: %v", err)
		}
	})

	sqlDB := sqlDBForTest(t, db)
	requireCardsListIndex(t, ctx, sqlDB, "HEAD", cardsListIndex, want)
	requireCardsListIndex(t, ctx, sqlDB, "HEAD", previousCardsListIndex, "")
	requireCardsListPlan(t, ctx, sqlDB)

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
	requireCardsListIndex(t, ctx, sqlDB, fmt.Sprint(beforeIndex), cardsListIndex, "")
	requireCardsListIndex(t, ctx, sqlDB, fmt.Sprint(beforeIndex), previousCardsListIndex, previous)
	var uniqueIndex string
	if err := sqlDB.QueryRowContext(ctx, `SELECT indexname FROM pg_indexes
		WHERE schemaname = 'public' AND tablename = 'cards' AND indexname = 'uq_cards_cardgroup_front'`).Scan(&uniqueIndex); err != nil {
		t.Fatalf("check uq_cards_cardgroup_front after rollback: %v", err)
	}

	if err := m.Migrate(afterIndex); err != nil {
		t.Fatalf("migrate to version %d: %v", afterIndex, err)
	}
	requireCardsListIndex(t, ctx, sqlDB, fmt.Sprint(afterIndex), cardsListIndex, want)
	requireCardsListIndex(t, ctx, sqlDB, fmt.Sprint(afterIndex), previousCardsListIndex, "")
	requireCardsListPlan(t, ctx, sqlDB)
}

func requireCardsListIndex(t *testing.T, ctx context.Context, sqlDB *sql.DB, at, name, want string) {
	t.Helper()
	var got string
	err := sqlDB.QueryRowContext(ctx, `SELECT indexdef FROM pg_indexes
		WHERE schemaname = 'public' AND tablename = 'cards' AND indexname = $1`, name).Scan(&got)
	if want == "" && errors.Is(err, sql.ErrNoRows) {
		return
	}
	if err != nil {
		t.Fatalf("query %s at %s: %v", name, at, err)
	}
	if got != want {
		t.Fatalf("%s at %s = %q, want %q", name, at, got, want)
	}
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
