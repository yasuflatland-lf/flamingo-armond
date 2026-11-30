import { graphql } from "@/generated";
import type { MyCardgroupsConnectionQueryVariables } from "@/generated/graphql";

// Cardgroup queries

/** Shared page size for myCardgroupsConnection — SSR seed and client must use the same value. */
export const CARDGROUPS_PAGE_SIZE = 20;

/**
 * Default variables for {@link MyCardgroupsConnectionDocument}. Every read
 * site — RSC seed, client `useQuery`, and cache reads/writes in mutation
 * `update` callbacks — MUST use this object (or spread from it) so Apollo's
 * cache key is identical across all three. Hard-coding `{ first: 20 }` in one
 * place and `{ first: 20, search: null }` in another silently splits the cache
 * and makes SSR seeds dead code.
 *
 * See: docs/pagination/variables-shape-must-match.md
 */
export const CARDGROUPS_DEFAULT_VARS: MyCardgroupsConnectionQueryVariables = {
  first: CARDGROUPS_PAGE_SIZE,
  search: null,
};

export const MyCardgroupsConnectionQuery = graphql(`
  query MyCardgroupsConnection(
    $first: Int
    $after: ID
    $search: String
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
        hasPreviousPage
        startCursor
        endCursor
      }
      totalCount
    }
  }
`);
