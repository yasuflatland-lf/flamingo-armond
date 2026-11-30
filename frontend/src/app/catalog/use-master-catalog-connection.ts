"use client";

import { NetworkStatus } from "@apollo/client";
import { useMemo } from "react";
import {
  MasterCatalogDocument,
  type MasterCatalogQuery,
  type MasterCatalogQueryVariables,
} from "@/generated/graphql";
import {
  type UseConnectionPaginationResult,
  useConnectionPagination,
} from "@/lib/pagination/use-connection-pagination";
import { CATALOG_DEFAULT_VARS, CATALOG_INITIAL, mergeCatalogConnection } from "./queries";

export type MasterCatalogConnection = MasterCatalogQuery["masterCatalog"];
export type MasterCatalogEdge = MasterCatalogConnection["edges"][number];

export interface UseMasterCatalogConnectionInput {
  searchQuery: string | null;
  /** Shown verbatim for every fetchMore failure (no backend message). */
  fetchMoreErrorMessage: string;
  /** Log prefix, e.g. "[catalog]" / "[merge-from-catalog]". */
  logScope: string;
  /** Passed straight to useConnectionPagination (the always-mounted merge sheet passes `!open || selectedDeck !== null`). */
  skip?: boolean;
}

export type UseMasterCatalogConnectionResult = UseConnectionPaginationResult<
  MasterCatalogQuery,
  MasterCatalogEdge,
  MasterCatalogConnection["pageInfo"],
  MasterCatalogQueryVariables
> & {
  /** `loading && edges.length === 0 && networkStatus !== NetworkStatus.fetchMore` */
  initialLoading: boolean;
};

/**
 * Wires the master catalog list for both /catalog and the merge-from-catalog sheet.
 * When `searchQuery` is null, both use `CATALOG_DEFAULT_VARS` verbatim so the cache
 * key matches the SSR seed. For a search, the hook spreads the defaults and overrides
 * `search`. It memoizes the variables so `useQuery` does not re-subscribe on unrelated
 * renders. See docs/pagination/variables-shape-must-match.md and .claude/rules/pagination.md.
 *
 * Callers translate the generic message before passing it in. The hook does not call
 * `useTranslations` and shows that message for every fetchMore failure without surfacing
 * the backend message.
 */
export function useMasterCatalogConnection({
  searchQuery,
  fetchMoreErrorMessage,
  logScope,
  skip,
}: UseMasterCatalogConnectionInput): UseMasterCatalogConnectionResult {
  const variables = useMemo(
    () =>
      searchQuery === null
        ? CATALOG_DEFAULT_VARS
        : { ...CATALOG_DEFAULT_VARS, search: searchQuery },
    [searchQuery],
  );

  const pagination = useConnectionPagination({
    document: MasterCatalogDocument,
    variables,
    searchQuery,
    selectConnection: (data) => data?.masterCatalog,
    buildFetchMoreVariables: (after, search) => ({ ...CATALOG_DEFAULT_VARS, after, search }),
    mergeConnection: mergeCatalogConnection,
    initial: CATALOG_INITIAL,
    resolveFetchMoreError: () => fetchMoreErrorMessage,
    logScope,
    skip,
  });
  const { loading, edges, networkStatus } = pagination;
  return {
    ...pagination,
    initialLoading: loading && edges.length === 0 && networkStatus !== NetworkStatus.fetchMore,
  };
}
