# Optimistic-rollback cache key MUST track the active query variables, not the default factory

> Part of the [pagination](../../.claude/rules/pagination.md) rules. Cross-referenced by `docs/backend.md` and `frontend/CLAUDE.md`.

A `cardsDefaultVars(cardgroupId)` factory produces the cache vars for the unfiltered query (e.g. `{ cardgroupId, first: 20, search: null }`). When the user has an active filter (e.g. `searchQuery !== null`), the live `useQuery` is keyed on a **different** cache entry. A delete handler that removes an edge via the default-vars factory calls `readQuery` on the unfiltered entry, which can return `null` and skip the optimistic remove. In the card list, the deleted row then stays visible until the server commit settles. The same miss affects bulk-delete `update` callbacks.

**Why:** Apollo's cache key is the canonical-stringified variables object. The default-vars factory and the active-query variables are only equal when no filter is active; as soon as `searchQuery !== null`, they diverge and target different cache entries. This is the dual of [`variables-shape-must-match.md` § "Variables shape MUST match between SSR seed and client cache reads"](variables-shape-must-match.md): that rule governs the three SSR-seed/client-query/update call sites all agreeing on the *default* key; this rule governs mutation `update` and optimistic-rollback callbacks agreeing with the *active* key.

**How to apply:** derive the edge removal read and rollback `writeQuery` vars from the same `queryVariables` memo that the component's active `useQuery` uses. Add `queryVariables` to the `useCallback` dep array. Reserve the default-vars factory for SSR seed and cold-cache base reads only. References: `frontend/src/app/cardgroups/[id]/edit/cards/cards-client.tsx` `handleDeleteRow` and the bulk-delete `update` callback — both switched from `cardsDefaultVars(cardgroupId)` to `queryVariables`. The same fix landed in `frontend/src/app/cardgroups/cardgroups-client.tsx` `handleDelete`, which previously hard-coded `CARDGROUPS_DEFAULT_VARS` and silently skipped the optimistic remove during any active search.

**Surface cold-cache misses in the cardgroup list — never swallow them.** When `readQuery` returns `null` (the active query has not yet been fetched into cache, e.g. a direct-navigation cold load), `removeMyCardgroupEdge` returns `null`. It also returns `null` when the row is missing. The caller must surface the miss to the user and return early. A silent skip leaves the deleted row visible until the next server round-trip completes, with no feedback to the user:

```ts
const removed = removeMyCardgroupEdge(apollo.cache, id, activeVars);
if (!removed) {
  console.warn("[cardgroups] handleDelete: cardgroup edge missing from active connection", { id });
  setDeleteCommitError(t("deleteReloadError"));
  return;
}
```

A cold-cache miss is an edge case (direct navigation without SSR seed), not an error — but it should be surfaced with a banner, not silently dropped.

## Roll back only the removed row

On Undo or a failed commit, read the current connection and reinsert only the edge this delete removed, and only if its `node.id` is absent. Preserve its original relative order among known rows. If that position cannot be recovered, use the saved index clamped to the current list length. See `takeConnectionEdge` and `reinsertConnectionEdge` in [connection-cache.ts](../../frontend/src/lib/apollo/connection-cache.ts).

Never write back a whole-list snapshot. With overlapping deletes, a snapshot can erase a row restored by another Undo or resurrect a row whose delete already committed.

When the active connection is cold, the card list still schedules the delete without making an optimistic change.
