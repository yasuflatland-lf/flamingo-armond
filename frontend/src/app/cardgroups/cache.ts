import type { ApolloCache } from "@apollo/client";
import type {
  MyCardgroupsConnectionQuery,
  MyCardgroupsConnectionQueryVariables,
} from "@/generated/graphql";
import { MyCardgroupsConnectionDocument } from "@/generated/graphql";
import {
  prependConnectionEdge,
  type RemovedConnectionEdge,
  reinsertConnectionEdge,
  takeConnectionEdge,
} from "@/lib/apollo/connection-cache";
import { CARDGROUPS_DEFAULT_VARS } from "./queries";

/**
 * The `node` projection carried by an edge of the `myCardgroupsConnection`
 * query — `{ __typename: "Cardgroup", id, name, updatedAt }`. Extracted from the
 * generated query type so callers pass a complete node and the helper stays in
 * sync with the document's selection set automatically.
 */
type MyCardgroupNode =
  MyCardgroupsConnectionQuery["myCardgroupsConnection"]["edges"][number]["node"];

/**
 * Prepend a freshly-created cardgroup as a new `{ cursor, node }` edge to the
 * cached `myCardgroupsConnection` and bump `totalCount`, so the new deck appears
 * on `/cardgroups` without a refetch.
 *
 * Shared by `useCreateCardgroup` (the `/cardgroups` feature), `useImportMaster`
 * (the `/catalog` feature, which seeds the cardgroups connection across features),
 * and `useSeedDefaultStarters` (onboarding). Each calls this from inside its
 * `__typename`-narrowed `update` callback after pulling the complete node off the
 * success payload.
 *
 * Delegates the warm-prepend / cold-build / dedup mechanics to the generic
 * `prependConnectionEdge`. The cold-cache build is supplied so a user landing on
 * `/cardgroups` or `/catalog` without an SSR seed still sees the new edge.
 * `CARDGROUPS_DEFAULT_VARS` keeps the cache key in sync with the `/cardgroups` SSR
 * seed and client `useQuery`; any mismatch makes this write invisible. See
 * .claude/rules/pagination.md.
 */
export function prependMyCardgroupEdge(cache: ApolloCache, node: MyCardgroupNode): void {
  prependConnectionEdge(cache, {
    document: MyCardgroupsConnectionDocument,
    variables: CARDGROUPS_DEFAULT_VARS,
    connectionField: "myCardgroupsConnection",
    edgeTypename: "CardgroupEdge",
    node,
    buildColdConnection: () => ({
      __typename: "CardgroupConnection" as const,
      edges: [{ __typename: "CardgroupEdge" as const, cursor: node.id, node }],
      pageInfo: {
        __typename: "PageInfo" as const,
        hasNextPage: false,
        hasPreviousPage: false,
        startCursor: node.id,
        endCursor: node.id,
      },
      totalCount: 1,
    }),
  });
}

/**
 * Optimistically remove a cardgroup edge from the cached `myCardgroupsConnection`
 * and decrement `totalCount` (clamped at 0). Return the removed edge and its
 * position for {@link reinsertMyCardgroupEdge} on Undo or a failed commit.
 *
 * Keep the normalized `Cardgroup:<id>` entity live during the undo window. The
 * delayed-delete flow evicts the entity and runs garbage collection only after
 * the `deleteCardgroup` mutation commits. An early eviction would change when
 * the entity disappears from other cache reads. Return `null` on a cold-cache
 * miss or missing row so the caller can surface a reload error.
 *
 * Pass the live `variables` object by reference so the cache key matches the
 * `useQuery`-keyed entry under any active search filter. See
 * `docs/pagination/optimistic-rollback-cache-key.md`. Resolve the edge by
 * `node.id` and treat `edge.cursor` as opaque per `.claude/rules/pagination.md`.
 */
export function removeMyCardgroupEdge(
  cache: ApolloCache,
  id: string,
  variables: MyCardgroupsConnectionQueryVariables,
): RemovedConnectionEdge | null {
  return takeConnectionEdge(cache, {
    document: MyCardgroupsConnectionDocument,
    variables,
    connectionField: "myCardgroupsConnection",
    id,
  });
}

/**
 * Reinsert only the removed cardgroup edge into the current connection when its
 * `node.id` is absent. Replaying a whole-list snapshot could overwrite changes
 * from overlapping deletes or their rollbacks.
 *
 * `variables` MUST be the same object passed to {@link removeMyCardgroupEdge}
 * so the rollback targets the same cache key.
 */
export function reinsertMyCardgroupEdge(
  cache: ApolloCache,
  removed: RemovedConnectionEdge,
  variables: MyCardgroupsConnectionQueryVariables,
): void {
  reinsertConnectionEdge(cache, {
    document: MyCardgroupsConnectionDocument,
    variables,
    connectionField: "myCardgroupsConnection",
    removed,
  });
}
