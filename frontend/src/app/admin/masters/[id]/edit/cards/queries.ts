import { graphql } from "@/generated";
import type { AdminMasterCardsConnectionQueryVariables } from "@/generated/graphql";
import { LIST_PAGE_SIZE } from "@/lib/pagination/page-size";

export const AdminMasterCardsConnectionQuery = graphql(`
  query AdminMasterCardsConnection(
    $masterCardgroupId: ID!
    $first: Int
    $after: ID
    $search: String
    $withTotalCount: Boolean! = true
  ) {
    adminMasterCardsConnection(
      masterCardgroupId: $masterCardgroupId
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

// Use this factory to keep Apollo cache keys identical across reads and writes.
export function masterCardsDefaultVars(
  masterCardgroupId: string,
): AdminMasterCardsConnectionQueryVariables {
  return {
    masterCardgroupId,
    first: LIST_PAGE_SIZE,
    search: null,
  };
}

export const AdminCreateMasterCard = graphql(`
  mutation AdminCreateMasterCard($input: NewMasterCardInput!) {
    adminCreateMasterCard(input: $input) {
      __typename
      ... on CreateMasterCardSuccess {
        masterCard {
          id
          front
          back
        }
      }
      ... on MasterCardDuplicateFrontError {
        message
        existingCardId
        existingBack
      }
    }
  }
`);

export const AdminUpdateMasterCard = graphql(`
  mutation AdminUpdateMasterCard($id: ID!, $input: UpdateMasterCardInput!) {
    adminUpdateMasterCard(id: $id, input: $input) {
      __typename
      ... on UpdateMasterCardSuccess {
        masterCard {
          id
          front
          back
        }
      }
      ... on InputValidationError {
        field
        message
      }
    }
  }
`);

export const AdminDeleteMasterCard = graphql(`
  mutation AdminDeleteMasterCard($id: ID!) {
    adminDeleteMasterCard(id: $id)
  }
`);

export const AdminDeleteMasterCards = graphql(`
  mutation AdminDeleteMasterCards($ids: [ID!]!) {
    adminDeleteMasterCards(ids: $ids)
  }
`);

export const AdminImportMasterCards = graphql(`
  mutation AdminImportMasterCards($input: ImportMasterCardsInput!) {
    adminImportMasterCards(input: $input) {
      inserted
      updated
      errors {
        line
        message
        kind
      }
    }
  }
`);
