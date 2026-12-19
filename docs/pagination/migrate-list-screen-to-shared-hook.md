# Migrating a list screen onto the shared `useConnectionPagination` hook

Cardgroups, catalog, admin masters and admin users use `useSearchableConnection`.
Card lists scoped to a deck use `useEntityCardsConnection`. Both hooks delegate
to `useConnectionPagination`, which owns the Apollo query, page requests and
IntersectionObserver.

## Why

The hook is the **sole owner** of the underlying `useQuery`. Everything the
screen previously read off its own `useQuery` result — `data` / `edges` /
`pageInfo` / `loading` / `networkStatus` / `error` / `refetch` — must now come
from the hook's return. A screen cannot keep a second `useQuery` for the same
document just to recover one of those fields without double-subscribing and
splitting the cache.

## What

### 1. Source `refetch` from the hook — never re-add a parallel `useQuery`

A screen that renders a query-error banner with a **Retry**, or a
mutation-conflict reload (admin users' `reloadEditedUser` after a
`ConcurrentUpdateError`), needs `refetch`. The hook exposes it
(`refetch: useQuery.Result<TData, TVars>["refetch"]`, returned straight from the
owned `useQuery`); take it from the hook return. Re-adding a
`useQuery(SameDocument, …)` purely to obtain `refetch` double-subscribes to the
same document and can split the cache. Admin users / masters, cardgroups,
catalog, and catalog deck detail consume `refetch` for query-error Retry;
admin users also use it for mutation-conflict reload. The cardgroup cards and
admin master cards screens do not use it. The admin screens were its first
consumers, so it was added to the hook during the admin migration rather than
the original extraction.

### 2. Keep the screen's OTHER query hooks

Migrating the **main** list query does not mean deleting the `useQuery` /
`useLazyQuery` import wholesale. Admin users keeps a `useQuery(AdminRolesQuery)`
and loads the selected user through `useSheetEditTarget`. These queries still
belong to the screen.

### 3. Preserve the exact cache-key variables

Pass the list's unfiltered variables object as `defaultVars`. The searchable
hook uses that object for a null search and overrides `search` for a filtered
query. Use the same defaults for SSR cache seeding and mutation cache writes.
An owner-scoped card list supplies a defaults factory keyed by the deck ID.
See [the cache-key contract](variables-shape-must-match.md).

### 4. Move the screen's entry in the regression guard

In `frontend/src/app/pagination-ref-triplet-removal-rule.test.ts`,
`ioOwningSites` contains the underlying pagination hook. `migratedSites`
contains its two direct callers. Register the client or wrapper that calls
`useSearchableConnection` in `searchableConnectionSites`. The guard checks
both the designated hook and the absence of inline observer logic.

## How to apply

1. For a searchable list, bind the query document, connection field, default
   variables and log scope with `defineListConnectionConfig`. Choose the
   fetch-more error and skeleton policies for the screen and pass its debounced
   search and localized fallback to `useSearchableConnection`. For cards,
   bind the owner-scoped defaults with `defineEntityCardsConnectionConfig`
   and pass the owner ID and the complete RSC-fetched `initialConnection` to
   `useEntityCardsConnection`. Edit pages pass `null` when the connection is
   missing. The shared hook supplies the empty-page fallback using
   `EMPTY_PAGE_INFO`. Catalog deck detail requires a connection and seeds the
   Apollo cache directly with the fetched value.
2. Wire the screen's Retry buttons to the hook's `retryFetchMore` (the fetchMore
   banner) and `refetch` (the initial-query-error banner). See
   [`hook-expose-actions-not-setters.md`](../frontend/typescript-conventions/hook-expose-actions-not-setters.md).
3. Keep the screen-specific concerns in place: mutation handlers + cache writes,
   the delete `cache.modify` filter, the edit-sheet lazy query, and the
   conflict-banner reload
   ([`preserve-banner-across-same-entity-refetch.md`](../frontend/typescript-conventions/preserve-banner-across-same-entity-refetch.md)).
4. Post-flight grep — must be empty (the hook is the only owner, and it is a
   `.ts` file):

   ```bash
   grep -rln "requestNextPageFromObserver\|new IntersectionObserver" \
     frontend/src/app --include='*.tsx' | grep -v test
   ```
