package database_test

import (
	"context"
	"database/sql"
	"testing"

	"github.com/google/uuid"
)

func setupUpsertFixture(t *testing.T, ctx context.Context, sqlDB *sql.DB) string {
	t.Helper()
	ownerID := uuid.NewString()
	if _, err := sqlDB.ExecContext(ctx,
		`INSERT INTO auth.users (id, email) VALUES ($1, $2)`,
		ownerID, ownerID+"@upsert-spec"); err != nil {
		t.Fatalf("insert auth.users: %v", err)
	}
	groupID := uuid.NewString()
	if _, err := sqlDB.ExecContext(ctx,
		`INSERT INTO public.cardgroups (id, owner_id, name) VALUES ($1, $2, $3)`,
		groupID, ownerID, "upsert-spec-group"); err != nil {
		t.Fatalf("insert cardgroup: %v", err)
	}
	return groupID
}

func TestCardsUpsertIndex_DistinctCardgroupsAllowSameFront(t *testing.T) {
	ctx := context.Background()
	db := openMigratedDB(t)
	defer db.Close()

	sqlDB := sqlDBForTest(t, db)
	groupA := setupUpsertFixture(t, ctx, sqlDB)
	groupB := setupUpsertFixture(t, ctx, sqlDB)

	const sharedFront = "cross-group-front"

	if _, err := sqlDB.ExecContext(ctx,
		`INSERT INTO public.cards (id, cardgroup_id, front, back) VALUES ($1, $2, $3, $4)`,
		uuid.NewString(), groupA, sharedFront, "back-A",
	); err != nil {
		t.Fatalf("insert card into groupA: %v", err)
	}
	if _, err := sqlDB.ExecContext(ctx,
		`INSERT INTO public.cards (id, cardgroup_id, front, back) VALUES ($1, $2, $3, $4)`,
		uuid.NewString(), groupB, sharedFront, "back-B",
	); err != nil {
		t.Fatalf("insert card into groupB (same front, different cardgroup): %v", err)
	}

	var count int
	if err := sqlDB.QueryRowContext(ctx,
		`SELECT count(*) FROM public.cards WHERE front = $1`, sharedFront,
	).Scan(&count); err != nil {
		t.Fatalf("count cards by front: %v", err)
	}
	if count != 2 {
		t.Fatalf("expected 2 cards with front=%q (one per cardgroup), got %d", sharedFront, count)
	}
}
