import { graphql } from "@/generated";
import type { CatalogMasterCardsConnectionQueryVariables } from "@/generated/graphql";
import { LIST_PAGE_SIZE } from "@/lib/pagination/page-size";

export const CatalogMasterCardsConnectionQuery = graphql(`
  query CatalogMasterCardsConnection(
    $masterCardgroupId: ID!
    $first: Int
    $after: ID
    $search: String
    $withTotalCount: Boolean! = true
  ) {
    masterCardsConnection(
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

export const CatalogMasterDeckQuery = graphql(`
  query CatalogMasterDeck($id: ID!) {
    masterCardgroup(id: $id) {
      id
      name
      description
    }
  }
`);

// Omitting search on one side and passing null on the other splits Apollo's cache and wastes the SSR seed.
export function catalogCardsDefaultVars(
  masterCardgroupId: string,
): CatalogMasterCardsConnectionQueryVariables {
  return {
    masterCardgroupId,
    first: LIST_PAGE_SIZE,
    search: null,
  };
}
