import { graphql } from "@/generated";
import type { MasterCatalogQueryVariables } from "@/generated/graphql";
import { LIST_PAGE_SIZE } from "@/lib/pagination/page-size";

// Apollo uses different cache keys when search is omitted and when it is explicitly null.
export const CATALOG_DEFAULT_VARS: MasterCatalogQueryVariables = {
  first: LIST_PAGE_SIZE,
  search: null,
};

// A shared fragment prevents the node selections from drifting apart.
export const CatalogDeckFieldsFragment = graphql(`
  fragment CatalogDeckFields on MasterCardgroup {
    id
    name
    description
    cardCount
  }
`);

export const MasterCatalogQuery = graphql(`
  query MasterCatalog(
    $first: Int
    $after: ID
    $search: String
    $withTotalCount: Boolean! = true
  ) {
    masterCatalog(
      first: $first
      after: $after
      search: $search
    ) {
      edges {
        cursor
        node {
          id
          ...CatalogDeckFields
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

export const ImportMasterCardgroupMutation = graphql(`
  mutation ImportMasterCardgroup($masterCardgroupId: ID!) {
    importMasterCardgroup(masterCardgroupId: $masterCardgroupId) {
      __typename
      ... on ImportMasterCardgroupSuccess {
        cardgroup {
          id
          name
          updatedAt
        }
      }
      ... on MasterNotFoundError {
        message
      }
      ... on CardgroupLimitReachedError {
        message
        limit
        current
      }
    }
  }
`);
