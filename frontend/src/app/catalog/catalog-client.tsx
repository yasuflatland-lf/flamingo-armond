"use client";

import { useTranslations } from "next-intl";
import { PaginatedListScreen } from "@/components/layout/paginated-list-screen";
import { SearchInput } from "@/components/search/search-input";
import { CATALOG_DEFAULT_VARS } from "@/features/catalog/documents";
import {
  type MasterCatalogConnection,
  useMasterCatalogConnection,
} from "@/features/catalog/use-master-catalog-connection";
import { MasterCatalogDocument } from "@/generated/graphql";
import { useHeaderTakeoverSearch } from "@/hooks/use-header-takeover-search";
import { useSeedConnectionCache } from "@/lib/pagination/use-seed-connection-cache";
import { CatalogListItem } from "./catalog-list-item";

interface CatalogClientProps {
  initialConnection: MasterCatalogConnection | null;
}

/**
 * Client component for the /catalog list.
 *
 * Wires:
 *  - SSR seed: writes initialConnection into the cache once synchronously during
 *    render (before useQuery runs) via apollo.writeQuery so useQuery (cache-first)
 *    renders immediately without a network round-trip. CATALOG_DEFAULT_VARS keeps
 *    the cache key identical to the SSR seed and the client useQuery — any
 *    mismatch silently splits the cache.
 *  - Debounced search (300ms; search.input → searchQuery), passed as the `search`
 *    variable on MasterCatalogQuery.
 *  - Infinite scroll via useMasterCatalogConnection, which delegates to useSearchableConnection.
 *    The underlying pagination hook owns the IntersectionObserver and the in-flight
 *    useRef<boolean> guard (per docs/pagination/intersection-observer-in-flight-guard.md).
 *  - fetchMoreError halt gate — the observer short-circuits while an error banner
 *    is showing; the user must click Retry to resume.
 */
export default function CatalogClient({ initialConnection }: CatalogClientProps) {
  const t = useTranslations("Catalog");
  const tCommon = useTranslations("Common");

  const search = useHeaderTakeoverSearch();
  const searchQuery = search.query;

  // Seed the SSR connection into the cache synchronously before useQuery runs.
  // CATALOG_DEFAULT_VARS keeps the cache key identical to the SSR seed and the
  // client useQuery — any mismatch silently splits the cache.
  useSeedConnectionCache({
    document: MasterCatalogDocument,
    variables: CATALOG_DEFAULT_VARS,
    data: { masterCatalog: initialConnection },
    warnScope: "catalog-client",
  });

  const connection = useMasterCatalogConnection({
    searchQuery,
    fetchMoreErrorMessage: t("fetchMoreError"),
    logScope: "[catalog]",
  });
  const { edges } = connection;

  return (
    <PaginatedListScreen
      search={{
        search,
        placeholder: t("searchPlaceholder"),
        ariaLabel: t("searchAriaLabel"),
      }}
      desktopSearch={
        <div className="mb-2 hidden md:block">
          <SearchInput
            placeholder={t("searchPlaceholder")}
            value={search.input}
            onChange={(e) => search.setInput(e.target.value)}
            aria-label={t("searchAriaLabel")}
            data-testid="catalog-search"
          />
        </div>
      }
      title={t("title")}
      connection={connection}
      copy={{
        loadingMore: t("loadingMore"),
        viewForbidden: tCommon("forbidden"),
        sessionExpired: t("sessionExpired"),
        signInAgain: t("signInAgain"),
        retry: tCommon("retry"),
      }}
      firstLoad={{ mode: "inline", label: tCommon("loading") }}
      emptyState={
        <p className="text-sm text-muted-foreground" data-testid="catalog-empty">
          {t("noDecks")}
        </p>
      }
      emptySearchState={
        <p className="text-sm text-muted-foreground" data-testid="catalog-empty-search">
          {t("noMatch", { query: searchQuery ?? "" })}
        </p>
      }
      testIdPrefix="catalog"
    >
      {edges.length > 0 && (
        <ul className="space-y-2" data-testid="catalog-list">
          {edges.map((edge) => (
            <CatalogListItem key={edge.cursor} node={edge.node} />
          ))}
        </ul>
      )}
    </PaginatedListScreen>
  );
}
