"use client";

import { useTranslations } from "next-intl";
import type { ReactNode } from "react";
import { ConnectionListFooter } from "@/components/layout/connection-list-footer";
import { ListingPageShell } from "@/components/layout/listing-page-shell";
import { SearchTakeoverBar } from "@/components/search/search-takeover-bar";
import { QueryErrorBanner, type QueryErrorBannerCopy } from "@/components/ui/query-error-banner";
import type { useHeaderTakeoverSearch } from "@/hooks/use-header-takeover-search";
import { classifyQueryError } from "@/lib/apollo/errors";
import type { UseSearchableConnectionResult } from "@/lib/pagination/use-searchable-connection";

type ListConnectionState = Pick<
  UseSearchableConnectionResult<unknown, Record<string, unknown>, never>,
  | "totalCount"
  | "initialLoading"
  | "fetchingMore"
  | "fetchMoreError"
  | "retryFetchMore"
  | "sentinelRef"
  | "queryError"
> & {
  edges: readonly unknown[];
  pageInfo: { hasNextPage: boolean };
  refetch: () => void;
};

interface PaginatedListScreenProps {
  search: {
    search: ReturnType<typeof useHeaderTakeoverSearch>;
    placeholder: string;
    ariaLabel: string;
  };
  /** Desktop-only search box, rendered into the toolbar slot. */
  desktopSearch: ReactNode;
  title: ReactNode;
  primaryActions?: ReactNode;
  /** The slice of useSearchableConnection's result the scaffold renders. */
  connection: ListConnectionState;
  copy: QueryErrorBannerCopy & { loadingMore: string };
  firstLoad: { mode: "page"; skeleton: ReactNode } | { mode: "inline"; label: ReactNode };
  emptyState: ReactNode;
  emptySearchState: ReactNode;
  queryErrorClassName?: string;
  testIdPrefix: string;
  children: ReactNode;
}

/**
 * The scaffold handles mobile search, counts, loading, query errors, and pagination.
 * Screens provide desktop search, rows, sheets, custom banners, and empty states.
 * A mid-session refetch must skip the page skeleton to keep any open sheet mounted.
 */
export function PaginatedListScreen({
  search,
  desktopSearch,
  title,
  primaryActions,
  connection,
  copy,
  firstLoad,
  emptyState,
  emptySearchState,
  queryErrorClassName,
  testIdPrefix,
  children,
}: PaginatedListScreenProps) {
  const tCommon = useTranslations("Common");
  const { initialLoading, totalCount } = connection;
  if (initialLoading && firstLoad.mode === "page") return <>{firstLoad.skeleton}</>;

  const { search: searchInstance, placeholder, ariaLabel } = search;
  const queryErrorKind = classifyQueryError(connection.queryError);
  const showEmptyBranch = !initialLoading && !queryErrorKind && connection.edges.length === 0;
  const hasSearch = searchInstance.query !== null && searchInstance.query !== "";

  return (
    <>
      <SearchTakeoverBar
        open={searchInstance.searchOpen}
        value={searchInstance.input}
        onChange={searchInstance.setInput}
        onClear={searchInstance.clear}
        onClose={searchInstance.closeSearch}
        placeholder={placeholder}
        ariaLabel={ariaLabel}
      />
      <ListingPageShell
        title={title}
        count={totalCount}
        countLabel={tCommon("totalCount", { count: totalCount })}
        primaryActions={primaryActions}
        toolbar={desktopSearch}
      >
        {initialLoading && firstLoad.mode === "inline" && (
          <p className="text-sm text-muted-foreground" data-testid={`${testIdPrefix}-loading`}>
            {firstLoad.label}
          </p>
        )}

        <QueryErrorBanner
          kind={queryErrorKind}
          onRetry={connection.refetch}
          className={queryErrorClassName}
          testId={`${testIdPrefix}-query-error`}
          copy={copy}
        />

        {showEmptyBranch && !hasSearch && emptyState}

        {showEmptyBranch && hasSearch && emptySearchState}

        {children}

        <ConnectionListFooter
          sentinelRef={connection.sentinelRef}
          fetchMoreError={connection.fetchMoreError}
          onRetry={connection.retryFetchMore}
          fetchingMore={connection.fetchingMore}
          hasNextPage={connection.pageInfo.hasNextPage}
          retryLabel={tCommon("retry")}
          loadingMoreLabel={copy.loadingMore}
          testIdPrefix={testIdPrefix}
        />
      </ListingPageShell>
    </>
  );
}
