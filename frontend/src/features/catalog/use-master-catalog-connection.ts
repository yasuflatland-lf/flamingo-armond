"use client";

import {
  MasterCatalogDocument,
  type MasterCatalogQuery,
  type MasterCatalogQueryVariables,
} from "@/generated/graphql";
import {
  defineListConnectionConfig,
  type UseSearchableConnectionInput,
  type UseSearchableConnectionResult,
  useSearchableConnection,
} from "@/lib/pagination/use-searchable-connection";
import { CATALOG_DEFAULT_VARS } from "./documents";

const CATALOG_CONNECTION_CONFIG = defineListConnectionConfig({
  document: MasterCatalogDocument,
  connectionField: "masterCatalog",
  defaultVars: CATALOG_DEFAULT_VARS,
  logScope: "[catalog]",
  surfaceBackendFetchMoreError: false,
  skeletonOnFirstLoadOnly: false,
});

export type MasterCatalogConnection = MasterCatalogQuery["masterCatalog"];

export interface UseMasterCatalogConnectionInput extends UseSearchableConnectionInput {
  /** Identifies the catalog page or the merge-from-catalog sheet in warnings. */
  logScope: string;
}

export type UseMasterCatalogConnectionResult = UseSearchableConnectionResult<
  MasterCatalogQuery,
  MasterCatalogQueryVariables,
  "masterCatalog"
>;

export function useMasterCatalogConnection({
  logScope,
  ...input
}: UseMasterCatalogConnectionInput): UseMasterCatalogConnectionResult {
  return useSearchableConnection({ ...CATALOG_CONNECTION_CONFIG, logScope }, input);
}
