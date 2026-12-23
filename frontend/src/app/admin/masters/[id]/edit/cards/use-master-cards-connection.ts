import { useMemo } from "react";
import {
  AdminMasterCardsConnectionDocument,
  type AdminMasterCardsConnectionQuery,
  type AdminMasterCardsConnectionQueryVariables,
} from "@/generated/graphql";
import type { UseConnectionPaginationResult } from "@/lib/pagination/use-connection-pagination";
import { useSearchableConnection } from "@/lib/pagination/use-searchable-connection";
import { masterCardsDefaultVars } from "./queries";

type MasterCardEdge =
  AdminMasterCardsConnectionQuery["adminMasterCardsConnection"]["edges"][number];
type MasterCardConnectionPageInfo =
  AdminMasterCardsConnectionQuery["adminMasterCardsConnection"]["pageInfo"];

type MasterCardsConnection = AdminMasterCardsConnectionQuery["adminMasterCardsConnection"];

export type UseMasterCardsConnectionInput = {
  masterId: string;
  searchQuery: string | null;
  initialConnection: MasterCardsConnection | null;
  fetchMoreErrorMessage: string;
};

export type UseMasterCardsConnectionResult = UseConnectionPaginationResult<
  AdminMasterCardsConnectionQuery,
  MasterCardEdge,
  MasterCardConnectionPageInfo,
  AdminMasterCardsConnectionQueryVariables
>;

const BASE = {
  document: AdminMasterCardsConnectionDocument,
  connectionField: "adminMasterCardsConnection",
  logScope: "[master-cards-client]",
  surfaceBackendFetchMoreError: true,
  skeletonOnFirstLoadOnly: false,
} as const;

export function useMasterCardsConnection(
  input: UseMasterCardsConnectionInput,
): UseMasterCardsConnectionResult {
  const { masterId, searchQuery, initialConnection, fetchMoreErrorMessage } = input;
  const config = useMemo(
    () => ({ ...BASE, defaultVars: masterCardsDefaultVars(masterId) }),
    [masterId],
  );
  return useSearchableConnection(config, {
    searchQuery,
    fetchMoreErrorMessage,
    seed: { connection: initialConnection, mode: "fill" },
  });
}
