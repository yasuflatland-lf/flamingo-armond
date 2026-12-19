package database_test

import (
	"context"
	"testing"

	"backend/internal/database"
)

// TestSwipeRecordsCardgroupFKDownUpRoundtrip proves that the target migration
// drops and restores both the swipe_records.cardgroup_id foreign key and the
// single-column index that backs it, without leaving the schema behind the latest
// migration version.
//
// t.Parallel() is intentionally absent: the test runs a global migration
// down/up that would race other tests in the package.
func TestSwipeRecordsCardgroupFKDownUpRoundtrip(t *testing.T) {
	const (
		beforeCardgroupFK uint = 20260720000000
		afterCardgroupFK  uint = 20260721000000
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
	if _, ok := swipeRecordsCardgroupFKDeleteRule(t, ctx, sqlDB); !ok {
		t.Fatalf("precondition: foreign key %s must exist at HEAD", swipeRecordsCardgroupFKName)
	}
	if _, ok := swipeRecordsIndexDef(t, ctx, sqlDB, swipeRecordsCardgroupIndexName); !ok {
		t.Fatalf("precondition: index %s must exist at HEAD", swipeRecordsCardgroupIndexName)
	}

	m, err := database.NewMigrateInstanceForTest(testDSN)
	if err != nil {
		t.Fatalf("NewMigrateInstanceForTest: %v", err)
	}
	defer func() {
		if srcErr, dbErr := m.Close(); srcErr != nil || dbErr != nil {
			t.Logf("migrate close: src_err=%v db_err=%v", srcErr, dbErr)
		}
	}()

	// Reapply only the cardgroup FK below; t.Cleanup restores the rest.
	if err := m.Migrate(beforeCardgroupFK); err != nil {
		t.Fatalf("migrate to version %d: %v", beforeCardgroupFK, err)
	}
	if _, ok := swipeRecordsCardgroupFKDeleteRule(t, ctx, sqlDB); ok {
		t.Fatalf("foreign key %s survived the down migration", swipeRecordsCardgroupFKName)
	}
	if _, ok := swipeRecordsIndexDef(t, ctx, sqlDB, swipeRecordsCardgroupIndexName); ok {
		t.Fatalf("index %s survived the down migration", swipeRecordsCardgroupIndexName)
	}
	requireColumnExists(t, ctx, sqlDB, "swipe_records", "cardgroup_id")

	if err := m.Migrate(afterCardgroupFK); err != nil {
		t.Fatalf("migrate to version %d: %v", afterCardgroupFK, err)
	}
	rule, ok := swipeRecordsCardgroupFKDeleteRule(t, ctx, sqlDB)
	if !ok {
		t.Fatalf("foreign key %s was not restored by the up migration", swipeRecordsCardgroupFKName)
	}
	if rule != "c" {
		t.Fatalf("restored %s confdeltype=%q, want %q (ON DELETE CASCADE)", swipeRecordsCardgroupFKName, rule, "c")
	}
	if _, ok := swipeRecordsIndexDef(t, ctx, sqlDB, swipeRecordsCardgroupIndexName); !ok {
		t.Fatalf("index %s was not restored by the up migration", swipeRecordsCardgroupIndexName)
	}
}
