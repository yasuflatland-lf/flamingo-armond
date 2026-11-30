import { graphql } from "@/generated";
import type { MasterCatalogQueryVariables } from "@/generated/graphql";

// Master catalog queries

/** Shared page size for masterCatalog — SSR seed and client must use the same value. */
const CATALOG_PAGE_SIZE = 20;

/**
 * Default variables for {@link MasterCatalogDocument}. Every read site — RSC
 * seed, client `useQuery`, and cache reads/writes — MUST use this object (or
 * spread from it) so Apollo's cache key is identical across all three.
 * Hard-coding `{ first: 20 }` in one place and `{ first: 20, search: null }` in
 * another silently splits the cache and makes the SSR seed dead code.
 *
 * See: docs/pagination/variables-shape-must-match.md
 */
export const CATALOG_DEFAULT_VARS: MasterCatalogQueryVariables = {
  first: CATALOG_PAGE_SIZE,
  search: null,
};

/**
 * The `MasterCardgroup` field set shared by the catalog list row
 * ({@link CatalogListItem}), the onboarding chooser tile ({@link OnboardingDeckTile}),
 * and the merge-from-catalog sheet ({@link MergeFromCatalogSheet}).
 * `MasterCatalogQuery` (the /catalog list) and `OnboardingStartQuery` (the
 * /onboarding/start chooser) both spread this fragment. The merge sheet reads
 * the same `MasterCatalogQuery` via {@link useMasterCatalogConnection}, so all
 * three consumers share a single declared contract instead of hand-mirrored
 * node selections that can silently drift. Each consumer unmasks it via `useFragment`.
 */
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
        hasPreviousPage
        startCursor
        endCursor
      }
      totalCount
    }
  }
`);

// Master catalog mutations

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

export const MergeMasterCardgroupMutation = graphql(`
  mutation MergeMasterCardgroup($input: MergeMasterCardgroupInput!) {
    mergeMasterCardgroup(input: $input) {
      __typename
      ... on MergeMasterCardgroupSuccess {
        cardgroup {
          id
          name
          updatedAt
        }
        addedCount
        updatedCount
      }
      ... on MasterNotFoundError {
        message
      }
    }
  }
`);

export const MergeMasterCardgroupPreviewQuery = graphql(`
  query MergeMasterCardgroupPreview($input: MergeMasterCardgroupInput!) {
    mergeMasterCardgroupPreview(input: $input) {
      __typename
      ... on MergeMasterCardgroupPreview {
        addedCount
        updatedCount
      }
      ... on MasterNotFoundError {
        message
      }
    }
  }
`);
