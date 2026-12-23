import { useMemo } from "react";
import {
  CatalogMasterCardsConnectionDocument,
  type CatalogMasterCardsConnectionQuery,
  type CatalogMasterCardsConnectionQueryVariables,
} from "@/generated/graphql";
import type { UseConnectionPaginationResult } from "@/lib/pagination/use-connection-pagination";
import { useSearchableConnection } from "@/lib/pagination/use-searchable-connection";
import { catalogCardsDefaultVars } from "./queries";

type CatalogCardEdge = CatalogMasterCardsConnectionQuery["masterCardsConnection"]["edges"][number];
type CatalogCardPageInfo = CatalogMasterCardsConnectionQuery["masterCardsConnection"]["pageInfo"];

type CatalogCardsConnection = CatalogMasterCardsConnectionQuery["masterCardsConnection"];

export type UseCatalogCardsConnectionInput = {
  masterCardgroupId: string;
  searchQuery: string | null;
  initialConnection: CatalogCardsConnection | null;
  fetchMoreErrorMessage: string;
};

export type UseCatalogCardsConnectionResult = UseConnectionPaginationResult<
  CatalogMasterCardsConnectionQuery,
  CatalogCardEdge,
  CatalogCardPageInfo,
  CatalogMasterCardsConnectionQueryVariables
>;

const BASE = {
  document: CatalogMasterCardsConnectionDocument,
  connectionField: "masterCardsConnection",
  logScope: "[catalog-deck]",
  surfaceBackendFetchMoreError: true,
  skeletonOnFirstLoadOnly: false,
} as const;

export function useCatalogCardsConnection(
  input: UseCatalogCardsConnectionInput,
): UseCatalogCardsConnectionResult {
  const { masterCardgroupId, searchQuery, initialConnection, fetchMoreErrorMessage } = input;
  const config = useMemo(
    () => ({ ...BASE, defaultVars: catalogCardsDefaultVars(masterCardgroupId) }),
    [masterCardgroupId],
  );
  return useSearchableConnection(config, {
    searchQuery,
    fetchMoreErrorMessage,
    seed: { connection: initialConnection, mode: "replace" },
  });
}
