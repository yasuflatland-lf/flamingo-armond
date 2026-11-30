"use client";

import { NetworkStatus, type OperationVariables, type TypedDocumentNode } from "@apollo/client";
import { useCallback, useMemo } from "react";
import { getBackendErrorBanner } from "@/lib/apollo/errors";
import { EMPTY_PAGE_INFO } from "./empty-page-info";
import { makeMergeConnection } from "./make-merge-connection";
import type { EdgeOf, PageInfoOf } from "./types";
import {
  type UseConnectionPaginationResult,
  useConnectionPagination,
} from "./use-connection-pagination";

const EMPTY_CONNECTION = { edges: [], pageInfo: EMPTY_PAGE_INFO, totalCount: 0 };

type SearchableConnectionVariables = OperationVariables & {
  after?: string | number | null;
  search?: string | null;
};

export interface ListConnectionConfig<
  TData,
  TVars extends SearchableConnectionVariables,
  TConnKey extends keyof TData,
> {
  document: TypedDocumentNode<TData, TVars>;
  connectionField: TConnKey;
  /** Exact variables used for the unfiltered list's cache reads and writes. */
  defaultVars: TVars;
  logScope: string;
  surfaceBackendFetchMoreError: boolean;
  /** Keep open admin sheets mounted during refetch and search changes. */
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

export interface UseSearchableConnectionInput {
  searchQuery: string | null;
  fetchMoreErrorMessage: string;
  skip?: boolean;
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
  { searchQuery, fetchMoreErrorMessage, skip }: UseSearchableConnectionInput,
): UseSearchableConnectionResult<TData, TVars, TConnKey> {
  const {
    document,
    connectionField,
    defaultVars,
    logScope,
    surfaceBackendFetchMoreError,
    skeletonOnFirstLoadOnly,
  } = config;
  const variables = useMemo(
    () => (searchQuery === null ? defaultVars : { ...defaultVars, search: searchQuery }),
    [defaultVars, searchQuery],
  );
  const buildFetchMoreVariables = useCallback(
    (after: string | null, search: string | null) => ({ ...defaultVars, after, search }),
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
  const pagination = useConnectionPagination({
    document,
    variables,
    searchQuery,
    skip,
    logScope,
    selectConnection: (data) => data?.[connectionField] as Connection | undefined,
    buildFetchMoreVariables,
    mergeConnection,
    initial: EMPTY_CONNECTION as unknown as Connection,
    resolveFetchMoreError: (err) =>
      surfaceBackendFetchMoreError
        ? (getBackendErrorBanner(err) ?? fetchMoreErrorMessage)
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
