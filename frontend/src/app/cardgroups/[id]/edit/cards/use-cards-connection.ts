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
import {
  defineEntityCardsConnectionConfig,
  type UseEntityCardsConnectionInput,
  useEntityCardsConnection,
} from "@/lib/pagination/use-entity-cards-connection";

type CardsConnection = CardsByCardgroupConnectionQuery["cardsByCardgroupConnection"];

export type UseCardsConnectionInput = Omit<
  UseEntityCardsConnectionInput<CardsConnection>,
  "ownerId"
> & { cardgroupId: string };

export type UseCardsConnectionResult = UseConnectionPaginationResult<
  CardsByCardgroupConnectionQuery,
  CardEdge,
  CardConnectionPageInfo,
  CardsByCardgroupConnectionQueryVariables
>;

const CARDS_CONNECTION_CONFIG = defineEntityCardsConnectionConfig({
  document: CardsByCardgroupConnectionDocument,
  connectionField: "cardsByCardgroupConnection",
  defaultVars: cardsDefaultVars,
  logScope: "[cards-client]",
});

// Cards-by-cardgroup pagination — a thin wrapper over the shared
// useEntityCardsConnection factory. Binds the cards config and translates the
// route's `cardgroupId` to the factory's `ownerId`.
export function useCardsConnection(input: UseCardsConnectionInput): UseCardsConnectionResult {
  const { cardgroupId, ...rest } = input;
  return useEntityCardsConnection(CARDS_CONNECTION_CONFIG, { ownerId: cardgroupId, ...rest });
}
