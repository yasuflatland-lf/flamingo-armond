import { graphql } from "@/generated";
import type {
  CardsByCardgroupConnectionQuery as CardsByCardgroupConnectionQueryData,
  CardsByCardgroupConnectionQueryVariables,
} from "@/generated/graphql";
import { LIST_PAGE_SIZE } from "@/lib/pagination/page-size";

type Connection = CardsByCardgroupConnectionQueryData["cardsByCardgroupConnection"];
export type CardEdge = Connection["edges"][number];
export type CardConnectionPageInfo = Connection["pageInfo"];

export const CardsByCardgroupConnectionQuery = graphql(`
  query CardsByCardgroupConnection(
    $cardgroupId: ID!
    $first: Int
    $after: ID
    $search: String
    $withTotalCount: Boolean! = true
  ) {
    cardsByCardgroupConnection(
      cardgroupId: $cardgroupId
      first: $first
      after: $after
      search: $search
    ) {
      edges {
        cursor
        node {
          id
          front
          back
          cardgroupId
        }
      }
      pageInfo {
        hasNextPage
        endCursor
      }
      totalCount @include(if: $withTotalCount)
    }
  }
`);

// Apollo uses different cache keys when search is omitted and when it is explicitly null.
export function cardsDefaultVars(cardgroupId: string): CardsByCardgroupConnectionQueryVariables {
  return {
    cardgroupId,
    first: LIST_PAGE_SIZE,
    search: null,
  };
}

export const CreateCardMutation = graphql(`
  mutation CreateCard($input: NewCardInput!) {
    createCard(input: $input) {
      __typename
      ... on CreateCardSuccess {
        card {
          id
          front
          back
          cardgroupId
        }
      }
      ... on CardDuplicateFrontError {
        message
        existingCardId
        existingBack
      }
    }
  }
`);

export const UpdateCardMutation = graphql(`
  mutation UpdateCard($id: ID!, $input: UpdateCardInput!) {
    updateCard(id: $id, input: $input) {
      __typename
      ... on UpdateCardSuccess {
        card {
          id
          front
          back
          cardgroupId
        }
      }
      ... on InputValidationError {
        field
        message
      }
    }
  }
`);

export const DeleteCardMutation = graphql(`
  mutation DeleteCard($id: ID!) {
    deleteCard(id: $id)
  }
`);

export const DeleteCardsMutation = graphql(`
  mutation DeleteCards($ids: [ID!]!) {
    deleteCards(ids: $ids)
  }
`);
