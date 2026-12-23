import type { ApolloCache, OperationVariables, Reference } from "@apollo/client";
import { canonicalStringify } from "@apollo/client/utilities";
import type { TypedDocumentNode } from "@graphql-typed-document-node/core";

interface ConnectionEdge<TTypename extends string, TNode extends { id: string }> {
  __typename: TTypename;
  cursor: string;
  node: TNode;
}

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
  document: TypedDocumentNode<TData, TVariables>;
  variables: TVariables;
  connectionField: K;
  edgeTypename: string;
  node: TNode;
  // A cold-cache write would be discarded when the card page's own `useQuery` populates the connection.
  buildColdConnection?: () => TData[K];
}

interface RemoveConnectionEdgesInput<
  TData,
  TVariables extends OperationVariables,
  K extends keyof TData,
> {
  document: TypedDocumentNode<TData, TVariables>;
  variables: TVariables;
  connectionField: K;
  entityTypename: string;
  ids: string[];
  // Deletions may include unfetched pages, so the edge filter alone underestimates the removal.
  deletedCount: number;
}

// `writeQuery` normalizes the complete node projection into its standalone cache entry.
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
    recordPrependedNode(cache, document, connectionField, variables, node.id);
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
  recordPrependedNode(cache, document, connectionField, variables, node.id);
}

export interface RemovedConnectionEdge<TEdge = unknown> {
  edge: TEdge;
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

// Overlapping removals shift indices, so rollbacks need the shared original ID order to recover relative positions.
// Weak references allow the order to be collected once no removed-edge record needs it,
// avoiding explicit cleanup callbacks on commit or rollback.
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

function recordPrependedNode(
  cache: ApolloCache,
  document: object,
  connectionField: PropertyKey,
  variables: OperationVariables,
  id: string,
): void {
  recordPrependedId(cache, document, canonicalStringify([connectionField, variables]), id);
  if (!connectionOrders.get(cache)?.get(VARIANT_SCOPE)) return;

  cache.modify({
    fields: {
      [String(connectionField)](existing, { readField, storeFieldName }) {
        const firstEdge = (existing as CachedVariant).edges?.[0];
        if (firstEdge && readField<string>("id", firstEdge.node) === id) {
          recordPrependedId(cache, VARIANT_SCOPE, storeFieldName, id);
        }
        return existing;
      },
    },
  });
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

// Restoring a whole-list snapshot could resurrect a concurrently deleted row or erase a row restored by another Undo.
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
  connectionField: string;
  entityTypename: string;
  id: string;
}

// `cache.modify` visits every cached field instance, covering all active search-filter variants in one pass.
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
        // The edge cursor is an opaque "v1:..." or "v2:..." envelope that never equals the raw ID.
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
