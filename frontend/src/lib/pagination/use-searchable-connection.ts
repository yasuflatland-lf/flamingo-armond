"use client";

import { NetworkStatus, type OperationVariables, type TypedDocumentNode } from "@apollo/client";
import { useCallback, useMemo } from "react";
import { useBackendErrorText } from "@/lib/apollo/use-backend-error-text";
import { EMPTY_PAGE_INFO } from "./empty-page-info";
import { makeMergeConnection } from "./make-merge-connection";
import type { EdgeOf, PageInfoOf } from "./types";
import {
  type UseConnectionPaginationResult,
  useConnectionPagination,
} from "./use-connection-pagination";
import { useSeedConnectionCache } from "./use-seed-connection-cache";

const EMPTY_CONNECTION = { edges: [], pageInfo: EMPTY_PAGE_INFO, totalCount: 0 };

type SearchableConnectionVariables = OperationVariables & {
  after?: string | number | null;
  search?: string | null;
  withTotalCount?: boolean;
};

export interface ListConnectionConfig<
  TData,
  TVars extends SearchableConnectionVariables,
  TConnKey extends keyof TData,
> {
  document: TypedDocumentNode<TData, TVars>;
  connectionField: TConnKey;
  defaultVars: TVars;
  logScope: string;
  surfaceBackendFetchMoreError: boolean;
  // Keep open admin sheets mounted during refetch and search changes.
  skeletonOnFirstLoadOnly: boolean;
}

export function defineListConnectionConfig<
  TData,
  TVars extends SearchableConnectionVariables,
  TConnKey extends keyof TData,
>(
  config: ListConnectionConfig<TData, TVars, TConnKey>,
): ListConnectionConfig<TData, TVars, TConnKey> {
  return config;
}

export interface UseSearchableConnectionInput<TConnection = unknown> {
  searchQuery: string | null;
  fetchMoreErrorMessage: string;
  skip?: boolean;
  // Back navigation can supply a stale server page that would overwrite cached additions and deletions.
  seed?: { connection: TConnection | null; mode: "replace" | "fill" };
}

export type UseSearchableConnectionResult<
  TData,
  TVars extends SearchableConnectionVariables,
  TConnKey extends keyof TData,
> = UseConnectionPaginationResult<
  TData,
  EdgeOf<TData[TConnKey]>,
  PageInfoOf<TData[TConnKey]>,
  TVars
> & {
  initialLoading: boolean;
};

export function useSearchableConnection<
  TData,
  TVars extends SearchableConnectionVariables,
  TConnKey extends keyof TData,
>(
  config: ListConnectionConfig<TData, TVars, TConnKey>,
  { searchQuery, fetchMoreErrorMessage, skip, seed }: UseSearchableConnectionInput<TData[TConnKey]>,
): UseSearchableConnectionResult<TData, TVars, TConnKey> {
  const {
    document,
    connectionField,
    defaultVars,
    logScope,
    surfaceBackendFetchMoreError,
    skeletonOnFirstLoadOnly,
  } = config;
  const { bannerOf } = useBackendErrorText();
  const variables = useMemo(
    () => (searchQuery === null ? defaultVars : { ...defaultVars, search: searchQuery }),
    [defaultVars, searchQuery],
  );
  const buildFetchMoreVariables = useCallback(
    (after: string | null, search: string | null) => ({
      ...defaultVars,
      after,
      search,
      withTotalCount: false,
    }),
    [defaultVars],
  );
  const mergeConnection = useMemo(
    () => makeMergeConnection<TData>(connectionField),
    [connectionField],
  );
  type Connection = {
    edges: EdgeOf<TData[TConnKey]>[];
    pageInfo: PageInfoOf<TData[TConnKey]> & typeof EMPTY_PAGE_INFO;
    totalCount: number;
  };
  useSeedConnectionCache({
    document,
    variables: defaultVars,
    data: { [connectionField]: seed?.connection ?? null },
    mode: seed?.mode,
  });
  const pagination = useConnectionPagination({
    document,
    variables,
    searchQuery,
    skip,
    logScope,
    selectConnection: (data) => data?.[connectionField] as Connection | undefined,
    buildFetchMoreVariables,
    mergeConnection,
    initial: (seed?.connection ?? EMPTY_CONNECTION) as unknown as Connection,
    resolveFetchMoreError: (err) =>
      surfaceBackendFetchMoreError
        ? (bannerOf(err, fetchMoreErrorMessage) ?? fetchMoreErrorMessage)
        : fetchMoreErrorMessage,
  });
  const { edges, loading, networkStatus } = pagination;
  const initialLoading =
    edges.length === 0 &&
    (skeletonOnFirstLoadOnly
      ? networkStatus === NetworkStatus.loading
      : loading && networkStatus !== NetworkStatus.fetchMore);
  return { ...pagination, initialLoading };
}
