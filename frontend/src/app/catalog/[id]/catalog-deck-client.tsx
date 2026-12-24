"use client";

import { NetworkStatus } from "@apollo/client";
import { useTranslations } from "next-intl";
import { useState } from "react";
import { toast } from "sonner";
import { ReadOnlyCardRow } from "@/app/catalog/[id]/_components/read-only-card-row";
import { CardSearchInput } from "@/components/cardgroups/card-search-input";
import { ConnectionListFooter } from "@/components/layout/connection-list-footer";
import { SearchTakeoverBar } from "@/components/search/search-takeover-bar";
import { AuthErrorBanner } from "@/components/ui/auth-error-banner";
import { EmptyState } from "@/components/ui/empty-state";
import { ErrorBanner } from "@/components/ui/error-banner";
import { QueryErrorBanner } from "@/components/ui/query-error-banner";
import { useImportMasterAction } from "@/features/catalog/use-import-master-action";
import type { CatalogMasterCardsConnectionQuery } from "@/generated/graphql";
import { useHeaderTakeoverSearch } from "@/hooks/use-header-takeover-search";
import { classifyQueryError } from "@/lib/apollo/errors";
import type { CatalogDeck } from "./catalog-deck-header";
import { CatalogDeckHeader } from "./catalog-deck-header";
import { useCatalogCardsConnection } from "./use-catalog-cards-connection";

type Connection = CatalogMasterCardsConnectionQuery["masterCardsConnection"];

interface CatalogDeckClientProps {
  id: string;
  initialDeck: CatalogDeck;
  initialConnection: Connection;
}

export default function CatalogDeckClient({
  id,
  initialDeck,
  initialConnection,
}: CatalogDeckClientProps) {
  const t = useTranslations("Catalog");
  const tCards = useTranslations("Cards");
  const tCommon = useTranslations("Common");

  const search = useHeaderTakeoverSearch();

  const {
    edges,
    pageInfo,
    totalCount,
    fetchingMore,
    fetchMoreError,
    retryFetchMore,
    sentinelRef,
    networkStatus,
    queryError,
    refetch,
  } = useCatalogCardsConnection({
    masterCardgroupId: id,
    searchQuery: search.query,
    initialConnection,
    fetchMoreErrorMessage: tCards("fetchMoreFailed"),
  });
  const queryErrorKind = classifyQueryError(queryError);
  const rendersActiveQuery =
    networkStatus === NetworkStatus.ready || networkStatus === NetworkStatus.fetchMore;

  const [imported, setImported] = useState(false);
  const importAction = useImportMasterAction({
    blocked: imported,
    messages: { notFound: t("importNotFound"), rejected: t("importError") },
    onSuccess: () => {
      setImported(true);
      toast(t("importSuccess", { name: initialDeck.name }));
    },
  });

  return (
    <>
      <SearchTakeoverBar
        open={search.searchOpen}
        value={search.input}
        onChange={search.setInput}
        onClear={search.clear}
        onClose={search.closeSearch}
        placeholder={tCards("searchPlaceholder")}
        ariaLabel={tCards("searchAriaLabel")}
      />
      <main className="p-8">
        <CatalogDeckHeader
          deck={initialDeck}
          cardCount={totalCount}
          importing={importAction.importingId !== null && !imported}
          imported={imported}
          onImport={importAction.start}
        />

        <div className="space-y-3">
          {importAction.authError ? (
            <AuthErrorBanner
              testId="catalog-deck-import-auth-error"
              message={t("sessionExpired")}
              signInLabel={t("signInAgain")}
            />
          ) : null}

          {importAction.error ? (
            <ErrorBanner data-testid="catalog-deck-import-error">{importAction.error}</ErrorBanner>
          ) : null}

          <CardSearchInput value={search.input} onChange={search.setInput} />

          <QueryErrorBanner
            kind={queryErrorKind}
            onRetry={refetch}
            testId="catalog-deck-query-error"
            copy={{
              viewForbidden: tCommon("forbidden"),
              sessionExpired: t("sessionExpired"),
              signInAgain: t("signInAgain"),
              retry: tCommon("retry"),
            }}
          />

          {!queryErrorKind && edges.length === 0 && search.query && (
            <EmptyState
              className="rounded-md p-6"
              testId="catalog-deck-empty-search"
              body={t("deckEmptySearch", { query: search.query })}
            />
          )}

          {!queryErrorKind && edges.length === 0 && !search.query && (
            <EmptyState
              className="rounded-md p-6"
              testId="catalog-deck-empty"
              body={t("deckEmpty")}
            />
          )}

          {!queryErrorKind && edges.length > 0 && (
            <ul className="space-y-3" data-testid="catalog-deck-card-list">
              {edges.map((edge) => (
                <li key={edge.node.id}>
                  <ReadOnlyCardRow card={edge.node} />
                </li>
              ))}
            </ul>
          )}

          {/* A remounted sentinel can go unobserved if the effect dependencies stay unchanged.
              Hiding it prevents searches from paginating with the SSR cursor. */}
          <div hidden={queryErrorKind !== null || !rendersActiveQuery}>
            <ConnectionListFooter
              sentinelRef={sentinelRef}
              hasNextPage={pageInfo.hasNextPage}
              fetchingMore={fetchingMore}
              fetchMoreError={fetchMoreError}
              onRetry={retryFetchMore}
              retryLabel={tCommon("retry")}
              loadingMoreLabel={tCards("loadingMore")}
              testIdPrefix="catalog-deck"
            />
          </div>
        </div>
      </main>
    </>
  );
}
