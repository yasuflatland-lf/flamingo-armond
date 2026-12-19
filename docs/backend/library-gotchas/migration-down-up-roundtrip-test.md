# Migration down/up roundtrip test: prove the reverse path preserves data

> Part of the [Go library gotchas](../../../.claude/rules/go-library-gotchas.md) rules.

`golang-migrate` will happily apply a down migration that drops data the up migration would have backfilled — there is no built-in check that down + up restores the original state. A down migration tested only "does it run without error" is not enough: a missing `UPDATE` in the down direction silently turns every existing user's preference into `NULL` the first time an operator rolls back, and the loss is permanent because the down step deletes the source table on its way out.

The defensive shape is a **roundtrip test** that exercises both halves of the migration against the same fixtures and asserts the data survives.

## The pattern: seed at HEAD, migrate down, assert, migrate up, assert

For example, [`TestCardsPositionDownUpRoundtrip`](../../../backend/internal/database/cards_position_roundtrip_test.go) pins the schema immediately before and after the migration that adds `cards.position`.

```go
func TestCardsPositionDownUpRoundtrip(t *testing.T) {
	const (
		beforePosition uint = 20260521090000
		afterPosition  uint = 20260529090000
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
	requireColumnExists(t, ctx, sqlDB, "cards", "position")

	cardID := insertRoundtripCard(t, ctx, sqlDB)
	assertCardContent(t, ctx, sqlDB, cardID, "front text", "back text")
	assertCardPosition(t, ctx, sqlDB, cardID, 0)

	m, err := database.NewMigrateInstanceForTest(testDSN)
	if err != nil {
		t.Fatalf("NewMigrateInstanceForTest: %v", err)
	}
	defer func() {
		if srcErr, dbErr := m.Close(); srcErr != nil || dbErr != nil {
			t.Logf("migrate close: src_err=%v db_err=%v", srcErr, dbErr)
		}
	}()

	if err := m.Migrate(beforePosition); err != nil {
		t.Fatalf("migrate to version %d: %v", beforePosition, err)
	}

	requireColumnMissing(t, ctx, sqlDB, "cards", "position")
	assertCardContent(t, ctx, sqlDB, cardID, "front text", "back text")

	if err := m.Migrate(afterPosition); err != nil {
		t.Fatalf("migrate to version %d: %v", afterPosition, err)
	}

	requireColumnExists(t, ctx, sqlDB, "cards", "position")
	assertCardContent(t, ctx, sqlDB, cardID, "front text", "back text")
	assertCardPosition(t, ctx, sqlDB, cardID, 0)
}
```

Three assertion families are load-bearing:

1. **Data survives the roundtrip.** Every seeded value is checked after the down step and again after the up step. A silent data loss in either direction surfaces here.
2. **Absent values stay absent.** For a preference migration, seed a user with no preference and assert that they still have no preference after both directions. This catches a down migration that assigns an arbitrary `last_viewed_cardgroup_id`.
3. **Auxiliary objects (indexes, RLS policies) re-apply on the up step.** The re-up runs the same up SQL as a fresh boot; a dropped policy or index in the down path that the up path then forgets to re-create silently disables security or wrecks query plans. Count the policies / indexes explicitly.

## Cover the NULL-pref edge case separately

A `user_preferences` row whose `last_viewed_cardgroup_id` was nulled by `ON DELETE SET NULL` is a legitimate state but must not feed into the down migration as a value. A second, smaller test seeds only a NULL-pref row, migrates to the version before the target migration, and asserts that `users.last_viewed_cardgroup_id` remains NULL, with neither the literal string `"NULL"` nor a default cardgroup ID written. Restore the suite to the latest version after the assertion.

A roundtrip on a NULL-pref row is the migration analogue of "the empty string is also a valid value" — most data-shape bugs are at the boundary, not in the middle.

## Pin migration roundtrips by version number

**Always pin per-migration roundtrip tests by version number. Never use relative migration steps.** Declare typed `uint` constants at the top of the test for the schema versions before and after the target migration. Use `m.Migrate(beforeX)` to roll back and `m.Migrate(afterX)` to reapply the target. The migrator moves in either direction to the specified version. Relative step counts depend on the current migration version, so adding a later migration can silently retarget the test. Named versions keep the migration endpoints stable.

A test that exercises several migrations can pin the version at the end of that sequence. If the test needs to reapply all remaining migrations, use `database.Migrate(testDSN)`. Pure-index migrations can assert the index definitions before and after the target, as in [`TestCardgroupsOwnerUpdatedAtIndex_DownUpRoundtrip`](../../../backend/internal/database/cardgroups_owner_updated_at_index_test.go).

The generic [`TestMigrateDownUpRoundtrip`](../../../backend/internal/database/migrate_roundtrip_test.go) uses a full `m.Down()` followed by `database.Migrate(testDSN)`. When adding a migration, the only update to the existing roundtrip harness is to keep its `want` list of expected public tables current if the set of tables changes.

These are testcontainers integration tests that require Docker and a running Postgres. Compile-time checks such as `go build` and `go vet` cannot verify migration behavior. See [Migration test quality bar](../../backend-db.md#migration-test-quality-bar).

## Restore the suite state

Each test must restore the database to the latest migration version. Register `database.Migrate(testDSN)` in `t.Cleanup` before migrating down so that subsequent tests start with the expected schema even if an assertion fails.

## Reference

`TestResetLegacyNewCardRatio_RewritesLegacyUnreducedRow` (`new_card_ratio_reset_roundtrip_test.go`) and `TestSwipeRecordsCardgroupOrphanCleanupRoundtrip` (`swipe_records_orphan_cleanup_test.go`) cover the data-rewrite and cleanup variants. `TestMigrateDownUpRoundtrip` (`migrate_roundtrip_test.go`) is the generic full-cycle check that every application table, including `user_preferences`, is recreated after a full down/up. The general migration mechanics (filename format, `schema_migrations.dirty` recovery, BEGIN/COMMIT requirement for the pgx driver) are documented in [`docs/backend-db.md` § "Migrations"](../../backend-db.md#migrations).
