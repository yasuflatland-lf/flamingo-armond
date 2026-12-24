// Fixed IDs and timestamps keep snapshots stable across runs.

import type { CardConnectionPageInfo, CardEdge } from "@/features/cards/documents";
import type { CardsByCardgroupConnectionQuery } from "@/generated/graphql";

type Card = CardEdge["node"];
type CardConnection = CardsByCardgroupConnectionQuery["cardsByCardgroupConnection"];

// Zero padding keeps lexicographic and numeric ID order aligned.
export const cardsFixture: Card[] = [
  {
    __typename: "Card",
    id: "card-001",
    front: "front-001",
    back: "back-001",
    cardgroupId: "cardgroup-001",
  },
  {
    __typename: "Card",
    id: "card-002",
    front: "front-002",
    back: "back-002",
    cardgroupId: "cardgroup-001",
  },
  {
    __typename: "Card",
    id: "card-003",
    front: "front-003",
    back: "back-003",
    cardgroupId: "cardgroup-001",
  },
  {
    __typename: "Card",
    id: "card-004",
    front: "front-004",
    back: "back-004",
    cardgroupId: "cardgroup-001",
  },
  {
    __typename: "Card",
    id: "card-005",
    front: "front-005",
    back: "back-005",
    cardgroupId: "cardgroup-001",
  },
];

// The server uses card IDs as edge cursors.
export function cardsConnectionFixture(
  cards: Card[],
  hasNextPage: boolean,
  totalCount: number,
): CardConnection {
  const edges: CardEdge[] = cards.map((card) => ({
    __typename: "CardEdge",
    cursor: card.id,
    node: card,
  }));

  const pageInfo: CardConnectionPageInfo = {
    __typename: "PageInfo",
    hasNextPage,
    endCursor: cards[cards.length - 1]?.id ?? null,
  };

  return {
    __typename: "CardConnection",
    edges,
    pageInfo,
    totalCount,
  };
}
