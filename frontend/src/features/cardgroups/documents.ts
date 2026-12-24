import { graphql } from "@/generated";
import type { MyCardgroupsConnectionQueryVariables } from "@/generated/graphql";
import { LIST_PAGE_SIZE } from "@/lib/pagination/page-size";

// Apollo uses different cache keys when search is omitted and when it is explicitly null.
export const CARDGROUPS_DEFAULT_VARS: MyCardgroupsConnectionQueryVariables = {
  first: LIST_PAGE_SIZE,
  search: null,
};

export const MyCardgroupsConnectionQuery = graphql(`
  query MyCardgroupsConnection(
    $first: Int
    $after: ID
    $search: String
    $withTotalCount: Boolean! = true
  ) {
    myCardgroupsConnection(
      first: $first
      after: $after
      search: $search
    ) {
      edges {
        cursor
        node {
          id
          name
          updatedAt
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
