import { graphql } from "@/generated";
import type {
  MasterCatalogQuery as MasterCatalogQueryData,
  MasterCatalogQueryVariables,
} from "@/generated/graphql";
import { EMPTY_PAGE_INFO } from "@/lib/pagination/empty-page-info";
import { makeMergeConnection } from "@/lib/pagination/make-merge-connection";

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

type CatalogConnection = MasterCatalogQueryData["masterCatalog"];
type CatalogEdge = CatalogConnection["edges"][number];

/**
 * Render fallback for the catalog list's {@link useConnectionPagination}. Both
 * the /catalog page ({@link CatalogClient}) and the merge-from-catalog sheet
 * ({@link MergeFromCatalogSheet}) use this fallback through {@link useMasterCatalogConnection},
 * its only direct user. Sharing this empty-edges shape keeps the two consumers
 * from diverging on the same cache key ({@link CATALOG_DEFAULT_VARS}). The client seeds
 * the cache synchronously before `useQuery` runs, so this is never read on the happy path.
 */
export const CATALOG_INITIAL = {
  edges: [] as CatalogEdge[],
  pageInfo: EMPTY_PAGE_INFO,
  totalCount: 0,
};

/**
 * Concatenate the next page's edges onto the cached catalog connection.
 * {@link CatalogClient} and {@link MergeFromCatalogSheet} reach this reducer
 * through {@link useMasterCatalogConnection}, its only direct user. A single
 * module-level instance keeps the two consumers from diverging on the shared
 * {@link CATALOG_DEFAULT_VARS} cache entry and keeps the reducer identity
 * `useConnectionPagination` memoizes on stable across renders.
 */
export const mergeCatalogConnection = makeMergeConnection<MasterCatalogQueryData>("masterCatalog");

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
