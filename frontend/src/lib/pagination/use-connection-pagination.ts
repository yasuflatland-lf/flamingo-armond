import {
  type ErrorLike,
  NetworkStatus,
  type OperationVariables,
  type TypedDocumentNode,
} from "@apollo/client";
import { useQuery } from "@apollo/client/react";
import type { RefObject } from "react";
import { useCallback, useEffect, useEffectEvent, useLayoutEffect, useRef, useState } from "react";
import { getBackendFieldErrors } from "@/lib/apollo/errors";
import type { ConnectionShape, FetchNextPageInput, PageInfoLike } from "@/lib/pagination/types";

const CURSOR_ARGUMENT_FIELDS = ["after"] as const;

// Classify structurally via extensions per .claude/rules/frontend-rsc-error-handling.md.
function isDeadCursorError(err: unknown): boolean {
  const fields = getBackendFieldErrors(err);
  return CURSOR_ARGUMENT_FIELDS.some((field) => field in fields);
}

export interface UseConnectionPaginationInput<
  TData,
  TVars extends OperationVariables,
  TEdge,
  TPageInfo extends PageInfoLike,
> {
  document: TypedDocumentNode<TData, TVars>;
  // Memoize at the call site to avoid re-subscribing useQuery on each render.
  variables: TVars;
  searchQuery: string | null;
  selectConnection: (data: TData | undefined) => ConnectionShape<TEdge, TPageInfo> | undefined;
  buildFetchMoreVariables: (endCursor: string | null, searchQuery: string | null) => TVars;
  mergeConnection: (prev: TData, more: TData) => TData;
  initial: ConnectionShape<TEdge, TPageInfo>;
  resolveFetchMoreError: (err: unknown) => string;
  logScope: string;
  skip?: boolean;
}

export interface UseConnectionPaginationResult<
  TData,
  TEdge,
  TPageInfo,
  TVars extends OperationVariables,
> {
  edges: TEdge[];
  pageInfo: TPageInfo;
  totalCount: number;
  loading: boolean;
  networkStatus: NetworkStatus;
  fetchingMore: boolean;
  fetchMoreError: string | null;
  retryFetchMore: () => void;
  sentinelRef: RefObject<HTMLDivElement | null>;
  queryVariables: TVars;
  queryError: ErrorLike | undefined;
  refetch: useQuery.Result<TData, TVars>["refetch"];
}

export function useConnectionPagination<
  TData,
  TVars extends OperationVariables,
  TEdge,
  TPageInfo extends PageInfoLike,
>(
  input: UseConnectionPaginationInput<TData, TVars, TEdge, TPageInfo>,
): UseConnectionPaginationResult<TData, TEdge, TPageInfo, TVars> {
  const {
    document,
    variables,
    searchQuery,
    selectConnection,
    buildFetchMoreVariables,
    mergeConnection,
    initial,
    resolveFetchMoreError,
    logScope,
    skip,
  } = input;

  const [fetchMoreError, setFetchMoreError] = useState<string | null>(null);

  const sentinelRef = useRef<HTMLDivElement | null>(null);
  const fetchingRef = useRef(false);
  const deadCursorRef = useRef(false);
  const searchEpochRef = useRef(0);

  // biome-ignore lint/correctness/useExhaustiveDependencies: Each committed search change invalidates earlier requests, even when returning to the same search.
  useLayoutEffect(() => {
    searchEpochRef.current += 1;
  }, [searchQuery]);

  // In-flight page requests hold stale cursors when the search changes.
  // biome-ignore lint/correctness/useExhaustiveDependencies: searchQuery is an intentional trigger dependency; it is not referenced in the body because the effect resets derived IO state, not searchQuery itself.
  useEffect(() => {
    fetchingRef.current = false;
    deadCursorRef.current = false;
    setFetchMoreError(null);
  }, [searchQuery]);

  const {
    data,
    fetchMore,
    loading,
    networkStatus,
    error: queryError,
    refetch,
  } = useQuery(document, {
    variables,
    fetchPolicy: "cache-first",
    notifyOnNetworkStatusChange: true,
    skip,
  });

  const connection = selectConnection(data);
  const edges = connection?.edges ?? initial.edges;
  const pageInfo = connection?.pageInfo ?? initial.pageInfo;
  const totalCount = connection?.totalCount ?? initial.totalCount;

  const fetchNextPage = useCallback(
    ({ hasNextPage, endCursor, searchQuery }: FetchNextPageInput) => {
      if (fetchingRef.current || !hasNextPage) return;

      const epoch = searchEpochRef.current;
      fetchingRef.current = true;
      fetchMore({
        variables: buildFetchMoreVariables(endCursor, searchQuery),
        updateQuery: (prev, { fetchMoreResult }) => {
          if (epoch !== searchEpochRef.current || !fetchMoreResult) return prev;
          return mergeConnection(prev, fetchMoreResult);
        },
      })
        .then(() => {
          if (epoch !== searchEpochRef.current) return;
          deadCursorRef.current = false;
          setFetchMoreError(null);
        })
        .catch((err) => {
          if (epoch !== searchEpochRef.current) return;
          deadCursorRef.current = isDeadCursorError(err);
          // Backend error messages may carry user-authored content.
          console.warn(`${logScope} fetchMore failed`, {
            name: err instanceof Error ? err.name : "unknown",
            searchQuery,
            endCursor,
          });
          setFetchMoreError(resolveFetchMoreError(err));
        })
        .finally(() => {
          if (epoch !== searchEpochRef.current) return;
          fetchingRef.current = false;
        });
    },
    [fetchMore, buildFetchMoreVariables, mergeConnection, resolveFetchMoreError, logScope],
  );

  const requestNextPageFromObserver = useEffectEvent(() => {
    fetchNextPage({
      hasNextPage: pageInfo.hasNextPage,
      endCursor: pageInfo.endCursor ?? null,
      searchQuery,
    });
  });

  // Re-observing delivers a fresh initial record when the sentinel remains visible after a merge.
  // biome-ignore lint/correctness/useExhaustiveDependencies: edges.length is an intentional re-arm trigger; it is not referenced in the body because the effect detaches and re-attaches the observer after each page merge, not reads the edge count.
  useEffect(() => {
    if (!pageInfo.hasNextPage) return;
    if (fetchMoreError != null) return;
    const node = sentinelRef.current;
    if (!node) return;

    const observer = new IntersectionObserver((entries) => {
      if (!entries[0]?.isIntersecting || fetchingRef.current) return;
      requestNextPageFromObserver();
    });

    observer.observe(node);
    return () => observer.disconnect();
  }, [pageInfo.hasNextPage, fetchMoreError, edges.length]);

  const retryFetchMore = useCallback(() => {
    setFetchMoreError(null);
    if (deadCursorRef.current) {
      // Retrying a cursor that points to a deleted row can never succeed.
      // Re-arming the observer during refetch can re-send the dead cursor before pageInfo is refreshed.
      fetchingRef.current = true;
      refetch()
        .then(() => {
          deadCursorRef.current = false;
        })
        .catch((err) => {
          // Backend error messages may carry user-authored content.
          console.warn(`${logScope} refetch after dead cursor failed`, {
            name: err instanceof Error ? err.name : "unknown",
            searchQuery,
          });
          setFetchMoreError(resolveFetchMoreError(err));
        })
        .finally(() => {
          fetchingRef.current = false;
        });
      return;
    }
    fetchNextPage({
      hasNextPage: pageInfo.hasNextPage,
      endCursor: pageInfo.endCursor ?? null,
      searchQuery,
    });
  }, [
    fetchNextPage,
    pageInfo.endCursor,
    pageInfo.hasNextPage,
    searchQuery,
    refetch,
    resolveFetchMoreError,
    logScope,
  ]);

  const fetchingMore = networkStatus === NetworkStatus.fetchMore || (loading && edges.length > 0);

  return {
    edges,
    pageInfo,
    totalCount,
    loading,
    networkStatus,
    fetchingMore,
    fetchMoreError,
    retryFetchMore,
    sentinelRef,
    queryVariables: variables,
    queryError,
    refetch,
  };
}
