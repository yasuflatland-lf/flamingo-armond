# Optimistic-rollback cache key MUST track the active query variables, not the default factory

> Part of the [pagination](../../.claude/rules/pagination.md) rules. Cross-referenced by `docs/backend.md` and `frontend/CLAUDE.md`.

A `cardsDefaultVars(cardgroupId)` factory produces the cache vars for the unfiltered query (e.g. `{ cardgroupId, first: 20, search: null }`). When the user has an active filter (e.g. `searchQuery !== null`), the live `useQuery` is keyed on a **different** cache entry. A delete handler that removes an edge via the default-vars factory calls `readQuery` on the unfiltered entry, which can return `null` and skip the optimistic remove. In the card list, the deleted row then stays visible until the server commit settles. The same miss affects bulk-delete `update` callbacks.

**Why:** Apollo's cache key is the canonical-stringified variables object. The default-vars factory and the active-query variables are only equal when no filter is active; as soon as `searchQuery !== null`, they diverge and target different cache entries. This is the dual of [`variables-shape-must-match.md` § "Variables shape MUST match between SSR seed and client cache reads"](variables-shape-must-match.md): that rule governs the three SSR-seed/client-query/update call sites all agreeing on the *default* key; this rule governs mutation `update` and optimistic-rollback callbacks agreeing with the *active* key.

**How to apply:** derive the edge removal read and rollback `writeQuery` vars from the same `queryVariables` memo that the component's active `useQuery` uses. Add `queryVariables` to the `useCallback` dep array. Reserve the default-vars factory for SSR seed and cold-cache base reads only. References: `frontend/src/app/cardgroups/[id]/edit/cards/cards-client.tsx` `handleDeleteRow` and the bulk-delete `update` callback — both switched from `cardsDefaultVars(cardgroupId)` to `queryVariables`.

## Cardgroup deletion across cache variants

The list and detail screens both call [`useDeleteCardgroup`](../../frontend/src/app/cardgroups/use-delete-cardgroup.ts). It calls `takeConnectionEdgeAcrossVariants` to visit every cached instance of `myCardgroupsConnection` with `cache.modify`. Each removed edge is recorded with its `storeFieldName` and index. The hook schedules the delete even when there were no cached matches, which can happen when opening the detail screen directly.

On Undo or commit failure, `reinsertConnectionEdgeAcrossVariants` restores each recorded edge to its original relative position among known rows in that variant. If that position cannot be recovered, it uses the saved index clamped to the current list length. It checks the current variant for the same node ID before reinserting the edge and increasing `totalCount`. On success, `removeConnectionEdgeAcrossVariants` removes any matching edges fetched since scheduling and evicts the normalized entity.

## Roll back a single query variant

On Undo or a failed commit, read the current connection and reinsert only the edge this delete removed, and only if its `node.id` is absent. Preserve its original relative order among known rows. If that position cannot be recovered, use the saved index clamped to the current list length. When `prependConnectionEdge` adds a row during the undo window, it records the new ID ahead of the existing order for the same query variant, so restored rows remain below it. See `takeConnectionEdge`, `reinsertConnectionEdge`, and `prependConnectionEdge` in [connection-cache.ts](../../frontend/src/lib/apollo/connection-cache.ts).

Never write back a whole-list snapshot. With overlapping deletes, a snapshot can erase a row restored by another Undo or resurrect a row whose delete already committed.

When the active connection is cold, the card list still schedules the delete without making an optimistic change.
