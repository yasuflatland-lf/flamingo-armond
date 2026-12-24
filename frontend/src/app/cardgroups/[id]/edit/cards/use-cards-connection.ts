import { useMemo } from "react";
import {
  type CardConnectionPageInfo,
  type CardEdge,
  cardsDefaultVars,
} from "@/features/cards/documents";
import {
  CardsByCardgroupConnectionDocument,
  type CardsByCardgroupConnectionQuery,
  type CardsByCardgroupConnectionQueryVariables,
} from "@/generated/graphql";
import type { UseConnectionPaginationResult } from "@/lib/pagination/use-connection-pagination";
import { useSearchableConnection } from "@/lib/pagination/use-searchable-connection";

type CardsConnection = CardsByCardgroupConnectionQuery["cardsByCardgroupConnection"];

export type UseCardsConnectionInput = {
  cardgroupId: string;
  searchQuery: string | null;
  initialConnection: CardsConnection | null;
  fetchMoreErrorMessage: string;
};

export type UseCardsConnectionResult = UseConnectionPaginationResult<
  CardsByCardgroupConnectionQuery,
  CardEdge,
  CardConnectionPageInfo,
  CardsByCardgroupConnectionQueryVariables
>;

const BASE = {
  document: CardsByCardgroupConnectionDocument,
  connectionField: "cardsByCardgroupConnection",
  logScope: "[cards-client]",
  surfaceBackendFetchMoreError: true,
  skeletonOnFirstLoadOnly: false,
} as const;

export function useCardsConnection(input: UseCardsConnectionInput): UseCardsConnectionResult {
  const { cardgroupId, searchQuery, initialConnection, fetchMoreErrorMessage } = input;
  const config = useMemo(
    () => ({ ...BASE, defaultVars: cardsDefaultVars(cardgroupId) }),
    [cardgroupId],
  );
  return useSearchableConnection(config, {
    searchQuery,
    fetchMoreErrorMessage,
    seed: { connection: initialConnection, mode: "fill" },
  });
}
