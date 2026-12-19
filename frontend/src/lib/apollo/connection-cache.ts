import type { ApolloCache, OperationVariables, Reference } from "@apollo/client";
import { canonicalStringify } from "@apollo/client/utilities";
import type { TypedDocumentNode } from "@graphql-typed-document-node/core";

/**
 * Generic Relay-Connection cache helpers.
 *
 * The "prepend edge + bump totalCount" and "filter edge by node.id + clamp
 * totalCount at 0 + evict + gc" blocks were copy-pasted across every paginated
 * mutation hook. The cache invariants they enforce — resolve an edge by
 * `node.id` (never `edge.cursor`), clamp `totalCount` at `Math.max(0, …)`, use
 * `readQuery` + `writeQuery` when targeting one variant — are documented in `.claude/rules/pagination.md`. Centralizing the
 * mechanics here means a fix to any invariant lands once instead of being
 * hand-propagated to N call sites.
 *
 * Pass the live `variables` object by reference so the cache key matches
 * the `useQuery` entry under any active search filter. See
 * `docs/pagination/optimistic-rollback-cache-key.md`.
 */

/** A single `{ __typename, cursor, node }` edge of a Relay connection. */
interface ConnectionEdge<TTypename extends string, TNode extends { id: string }> {
  __typename: TTypename;
  cursor: string;
  node: TNode;
}

/** The minimal `<Type>Connection` shape these helpers read and write. */
interface CacheConnectionShape<TEdge> {
  __typename: string;
  edges: TEdge[];
  pageInfo: {
    __typename: "PageInfo";
    hasNextPage: boolean;
    hasPreviousPage: boolean;
    startCursor: string | null;
    endCursor: string | null;
  };
  totalCount: number;
}

interface PrependConnectionEdgeInput<
  TData,
  TVariables extends OperationVariables,
  K extends keyof TData,
  TNode extends { id: string },
> {
  /** The connection query document (provides `TData` / `TVariables`). */
  document: TypedDocumentNode<TData, TVariables>;
  /**
   * The live query variables, passed by reference so the cache key matches the
   * `useQuery`-keyed entry. Never re-spell this object.
   */
  variables: TVariables;
  /** The connection field key on `TData` (e.g. `"cardsByCardgroupConnection"`). */
  connectionField: K;
  /** The `__typename` of an edge (e.g. `"CardEdge"`). */
  edgeTypename: string;
  /** The complete node to prepend as a new edge. */
  node: TNode;
  /**
   * Build a fresh connection when the cache is cold (no SSR seed). Omit to
   * no-op on a cold cache — the card hooks rely on the page's own `useQuery`
   * to populate the connection, so a cold-cache write would be discarded.
   */
  buildColdConnection?: () => TData[K];
}

interface RemoveConnectionEdgesInput<
  TData,
  TVariables extends OperationVariables,
  K extends keyof TData,
> {
  /** The connection query document (provides `TData` / `TVariables`). */
  document: TypedDocumentNode<TData, TVariables>;
  /**
   * The live query variables, passed by reference so the cache key matches the
   * `useQuery`-keyed entry. Never re-spell this object.
   */
  variables: TVariables;
  /** The connection field key on `TData` (e.g. `"cardsByCardgroupConnection"`). */
  connectionField: K;
  /** The `__typename` of an entity, used to evict the normalized entry. */
  entityTypename: string;
  /** The ids of the nodes to remove (bulk delete passes many, per-row passes one). */
  ids: string[];
  /**
   * The number to decrement `totalCount` by, clamped at 0 — the deleted item may
   * live on a page that was never fetched into `edges`, so the array filter alone
   * underestimates the removal.
   */
  deletedCount: number;
}

/**
 * Prepend a freshly-created complete node as a new `{ cursor, node }` edge to
 * the cached connection and bump `totalCount`.
 *
 * Cold-cache behavior is caller-controlled:
 * - Omit `buildColdConnection` to no-op when `readQuery` returns `null` (the
 *   card hooks: the page's own `useQuery` owns connection population).
 * - Provide `buildColdConnection` to seed a fresh connection (create-from-anywhere
 *   cases that must surface the new edge on a route the user may land on directly).
 *
 * The dedup guard skips the write if an edge with the same `node.id` already
 * exists. No `cache.writeFragment` is needed: the prepended node carries its full
 * projection, so `writeQuery` normalizes it into the standalone `<Type>:<id>`
 * entry on its own.
 */
export function prependConnectionEdge<
  TData,
  TVariables extends OperationVariables,
  K extends keyof TData,
  TNode extends { id: string },
>(cache: ApolloCache, input: PrependConnectionEdgeInput<TData, TVariables, K, TNode>): void {
  const { document, variables, connectionField, edgeTypename, node, buildColdConnection } = input;

  const existing = cache.readQuery({ query: document, variables });

  const newEdge: ConnectionEdge<string, { id: string }> = {
    __typename: edgeTypename,
    cursor: node.id,
    node,
  };

  if (!existing) {
    if (!buildColdConnection) return;
    cache.writeQuery({
      query: document,
      variables,
      data: { [connectionField]: buildColdConnection() } as TData,
    });
    recordPrependedId(cache, document, canonicalStringify([connectionField, variables]), node.id);
    return;
  }

  const current = existing[connectionField] as CacheConnectionShape<
    ConnectionEdge<string, { id: string }>
  >;
  if (current.edges.some((edge) => edge.node.id === node.id)) return;

  const nextConnection = {
    ...current,
    edges: [newEdge, ...current.edges],
    totalCount: current.totalCount + 1,
  };

  cache.writeQuery({
    query: document,
    variables,
    data: { [connectionField]: nextConnection } as unknown as TData,
  });
  recordPrependedId(cache, document, canonicalStringify([connectionField, variables]), node.id);
}

/** A removed connection edge and its saved position for rollback. */
export interface RemovedConnectionEdge<TEdge = unknown> {
  /** The removed edge, including its full node projection. */
  edge: TEdge;
  /** The edge's position at removal time, used as the fallback on reinsertion. */
  index: number;
}

interface ConnectionQueryInput<
  TData,
  TVariables extends OperationVariables,
  K extends keyof TData,
> {
  document: TypedDocumentNode<TData, TVariables>;
  variables: TVariables;
  connectionField: K;
}

type EdgeWithId = { node: { id: string } };
type EdgeOrder = Map<string, number>;

// Earlier removals shift the indices seen by later removals. Share the original
// ID order per connection variant in both single-query and across-variant
// rollback helpers while the visible rows still follow it so overlapping
// rollbacks can recover the relative positions of removed rows.
// The WeakMap keeps the order alive while a removed-edge record is reachable.
// The connection lookup holds only a WeakRef to that order. Once no record
// needs it, the order can be collected and a later lookup prunes the stale
// entry, so neither commit nor rollback needs an explicit cleanup callback.
const removedEdgeOrders = new WeakMap<RemovedConnectionEdge, EdgeOrder>();
const removedVariantEdgeOrders = new WeakMap<RemovedVariantEdge, EdgeOrder>();
const VARIANT_SCOPE = {};
const connectionOrders = new WeakMap<
  ApolloCache,
  WeakMap<object, Map<string, WeakRef<EdgeOrder>>>
>();

function getConnectionOrder(
  cache: ApolloCache,
  scope: object,
  key: string,
  ids: readonly string[],
): EdgeOrder {
  let documents = connectionOrders.get(cache);
  if (!documents) {
    documents = new WeakMap();
    connectionOrders.set(cache, documents);
  }
  let variants = documents.get(scope);
  if (!variants) {
    variants = new Map();
    documents.set(scope, variants);
  }

  for (const [key, ref] of variants) {
    if (!ref.deref()) variants.delete(key);
  }

  const previous = variants.get(key)?.deref();
  if (previous) {
    let last = Number.NEGATIVE_INFINITY;
    const sameOrder = ids.every((id) => {
      const position = previous.get(id);
      if (position === undefined || position <= last) return false;
      last = position;
      return true;
    });
    if (sameOrder) return previous;
  }

  const order = new Map(ids.map((id, index) => [id, index]));
  variants.set(key, new WeakRef(order));
  return order;
}

function recordPrependedId(cache: ApolloCache, scope: object, key: string, id: string): void {
  const order = connectionOrders.get(cache)?.get(scope)?.get(key)?.deref();
  if (!order) return;

  let first = Number.POSITIVE_INFINITY;
  for (const position of order.values()) first = Math.min(first, position);
  order.set(id, first - 1);
}

function getReinsertionIndex(
  ids: readonly string[],
  savedIndex: number,
  order: EdgeOrder | undefined,
  id: string,
): number {
  const fallback = Math.min(savedIndex, ids.length);
  const position = order?.get(id);
  if (!order || position === undefined) return fallback;

  let last = Number.NEGATIVE_INFINITY;
  let afterPredecessor: number | undefined;
  let beforeSuccessor: number | undefined;
  for (const [index, neighborId] of ids.entries()) {
    const neighbor = order.get(neighborId);
    if (neighbor === undefined) continue;
    // A refetch may have reordered the visible rows.
    if (neighbor <= last) return fallback;
    last = neighbor;
    if (neighbor < position) afterPredecessor = index + 1;
    if (neighbor > position) beforeSuccessor ??= index;
  }

  return beforeSuccessor ?? afterPredecessor ?? fallback;
}

/**
 * Remove one edge by node ID and record its position for {@link reinsertConnectionEdge}.
 * The normalized entity remains in the cache during the undo window. A cold
 * connection or missing edge leaves the cache untouched.
 */
export function takeConnectionEdge<
  TData,
  TVariables extends OperationVariables,
  K extends keyof TData,
>(
  cache: ApolloCache,
  input: ConnectionQueryInput<TData, TVariables, K> & { id: string },
): RemovedConnectionEdge | null {
  const { document, variables, connectionField, id } = input;
  const existing = cache.readQuery({ query: document, variables });
  const current = existing?.[connectionField] as CacheConnectionShape<EdgeWithId> | undefined;
  if (!current) return null;

  const index = current.edges.findIndex((edge) => edge.node.id === id);
  const edge = current.edges[index];
  if (!edge) return null;

  const removed = { edge, index };
  removedEdgeOrders.set(
    removed,
    getConnectionOrder(
      cache,
      document,
      canonicalStringify([connectionField, variables]),
      current.edges.map((entry) => entry.node.id),
    ),
  );
  const edges = current.edges.slice();
  edges.splice(index, 1);
  cache.writeQuery({
    query: document,
    variables,
    data: {
      ...existing,
      [connectionField]: { ...current, edges, totalCount: Math.max(0, current.totalCount - 1) },
    } as TData,
  });
  return removed;
}

/**
 * Reinsert a missing edge into the current connection after Undo or a failed
 * commit. Restoring a whole-list snapshot could resurrect a concurrently
 * deleted row or erase a row restored by another Undo.
 *
 * Use the original relative order when neighboring rows are still known,
 * since overlapping deletes can shift numeric indices. Fall back to the
 * clamped index recorded by {@link takeConnectionEdge}.
 */
export function reinsertConnectionEdge<
  TData,
  TVariables extends OperationVariables,
  K extends keyof TData,
>(
  cache: ApolloCache,
  input: ConnectionQueryInput<TData, TVariables, K> & { removed: RemovedConnectionEdge },
): void {
  const { document, variables, connectionField, removed } = input;
  const existing = cache.readQuery({ query: document, variables });
  const current = existing?.[connectionField] as CacheConnectionShape<EdgeWithId> | undefined;
  if (!current) return;

  const edge = removed.edge as EdgeWithId;
  if (current.edges.some((entry) => entry.node.id === edge.node.id)) return;

  const edges = current.edges.slice();
  const index = getReinsertionIndex(
    edges.map((entry) => entry.node.id),
    removed.index,
    removedEdgeOrders.get(removed),
    edge.node.id,
  );
  edges.splice(index, 0, edge);
  cache.writeQuery({
    query: document,
    variables,
    data: {
      ...existing,
      [connectionField]: { ...current, edges, totalCount: current.totalCount + 1 },
    } as TData,
  });
}

export interface RemovedVariantEdge {
  storeFieldName: string;
  index: number;
  edge: unknown;
}

interface VariantEdgeInput {
  connectionField: string;
  id: string;
}

interface CachedVariant {
  edges?: ReadonlyArray<{ node: Reference }>;
  totalCount?: number;
}

/** Remove one edge from each cached variant and record its position for rollback. */
export function takeConnectionEdgeAcrossVariants(
  cache: ApolloCache,
  { connectionField, id }: VariantEdgeInput,
): RemovedVariantEdge[] {
  const removed: RemovedVariantEdge[] = [];

  cache.modify({
    fields: {
      [connectionField](existing, { readField, storeFieldName }) {
        const conn = existing as CachedVariant;
        if (!conn.edges) return existing;
        const ids = conn.edges.map((edge) => readField<string>("id", edge.node));
        const index = ids.indexOf(id);
        const edge = conn.edges[index];
        if (!edge) return existing;

        const entry = { storeFieldName, index, edge };
        removed.push(entry);
        if (ids.every((edgeId) => edgeId !== undefined)) {
          removedVariantEdgeOrders.set(
            entry,
            getConnectionOrder(cache, VARIANT_SCOPE, storeFieldName, ids),
          );
        }
        const edges = conn.edges.slice();
        edges.splice(index, 1);
        return { ...conn, edges, totalCount: Math.max(0, (conn.totalCount ?? 0) - 1) };
      },
    },
  });

  return removed;
}

/** Restore only the missing edge in each variant recorded at removal time. */
export function reinsertConnectionEdgeAcrossVariants(
  cache: ApolloCache,
  { connectionField, id, removed }: VariantEdgeInput & { removed: RemovedVariantEdge[] },
): void {
  if (removed.length === 0) return;
  const byVariant = new Map(removed.map((entry) => [entry.storeFieldName, entry]));

  cache.modify({
    fields: {
      [connectionField](existing, { readField, storeFieldName }) {
        const entry = byVariant.get(storeFieldName);
        const conn = existing as CachedVariant;
        if (!entry || !conn.edges) return existing;
        const ids = conn.edges.map((edge) => readField<string>("id", edge.node));
        if (ids.includes(id)) return existing;

        const edges = conn.edges.slice();
        const index = ids.every((edgeId) => edgeId !== undefined)
          ? getReinsertionIndex(ids, entry.index, removedVariantEdgeOrders.get(entry), id)
          : Math.min(entry.index, edges.length);
        edges.splice(index, 0, entry.edge as (typeof edges)[number]);
        return { ...conn, edges, totalCount: (conn.totalCount ?? 0) + 1 };
      },
    },
  });
}

/**
 * Remove edges whose `node.id` is in `ids` from the cached connection, decrement
 * `totalCount` (clamped at 0), then evict + gc the normalized entities.
 *
 * Covers both bulk delete (`ids.length > 1`) and per-row delete (`ids.length === 1`).
 * No-ops on a cold cache for the edge filter, but always evicts + gcs so the
 * normalized entries are dropped regardless of whether the connection was seeded.
 */
export function removeConnectionEdges<
  TData,
  TVariables extends OperationVariables,
  K extends keyof TData,
>(cache: ApolloCache, input: RemoveConnectionEdgesInput<TData, TVariables, K>): void {
  const { document, variables, connectionField, entityTypename, ids, deletedCount } = input;

  const existing = cache.readQuery({ query: document, variables });
  if (existing) {
    const current = existing[connectionField] as CacheConnectionShape<
      ConnectionEdge<string, { id: string }>
    >;
    const nextConnection = {
      ...current,
      edges: current.edges.filter((edge) => !ids.includes(edge.node.id)),
      totalCount: Math.max(0, current.totalCount - deletedCount),
    };
    cache.writeQuery({
      query: document,
      variables,
      data: { [connectionField]: nextConnection } as unknown as TData,
    });
  }

  for (const id of ids) {
    cache.evict({ id: cache.identify({ __typename: entityTypename, id }) });
  }
  cache.gc();
}

interface RemoveConnectionEdgeAcrossVariantsInput {
  /** The connection field key on the root query (e.g. `"adminMasters"`, `"users"`). */
  connectionField: string;
  /** The `__typename` of the entity, used to evict the normalized entry. */
  entityTypename: string;
  /** The id of the node to remove from every cached variant of the connection. */
  id: string;
}

/**
 * Remove the edge whose `node.id` matches `id` from EVERY cached variant of the
 * connection field (across all `search`/filter argument keys at once), decrement
 * each variant's `totalCount` (clamped at 0), then evict + gc the normalized entity.
 *
 * This uses `cache.modify` deliberately — unlike `removeConnectionEdges`, which
 * targets a single `variables` key via `readQuery`/`writeQuery`, `cache.modify`
 * visits every cached instance of the field, so a delete drops the entity from
 * all active search-filter variants in one pass. The filter resolves the edge by
 * the normalized `node.id` (never `edge.cursor`, which is an opaque "v1:..." or
 * "v2:..." envelope that never equals the raw id) and short-circuits when nothing matched so an
 * unaffected variant keeps its cached reference. See `.claude/rules/pagination.md`.
 */
export function removeConnectionEdgeAcrossVariants(
  cache: ApolloCache,
  input: RemoveConnectionEdgeAcrossVariantsInput,
): void {
  const { connectionField, entityTypename, id } = input;

  cache.modify({
    fields: {
      [connectionField](existing, { readField }) {
        const conn = existing as CachedVariant;
        if (!conn.edges) return existing;
        // Filter by the normalized node id, not by `cursor` (the edge cursor is
        // an opaque "v1:..." / "v2:..." envelope that never equals the raw id).
        const next = conn.edges.filter((edge) => readField<string>("id", edge.node) !== id);
        if (next.length === conn.edges.length) return existing;
        return { ...conn, edges: next, totalCount: Math.max(0, (conn.totalCount ?? 0) - 1) };
      },
    },
  });

  const cacheId = cache.identify({ __typename: entityTypename, id });
  if (cacheId) {
    cache.evict({ id: cacheId });
    cache.gc();
  }
}
