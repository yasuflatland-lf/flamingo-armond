"use client";

import { useApolloClient, useMutation } from "@apollo/client/react";
import { useCallback, useMemo } from "react";
import { cardsDefaultVars } from "@/app/cardgroups/[id]/edit/cards/queries";
import { MergeMasterCardgroupMutation } from "@/app/catalog/queries";
import {
  CardsByCardgroupConnectionDocument,
  type CardsByCardgroupConnectionQueryVariables,
} from "@/generated/graphql";
import { classifyAndLogAuthOutcome } from "@/lib/apollo/errors";

export type MergeFromCatalogOutcome =
  | { status: "success"; addedCount: number; updatedCount: number }
  | { status: "not_found" }
  | { status: "auth"; kind: "unauthenticated" | "forbidden" }
  | { status: "rejected" };

/**
 * Wraps `mergeMasterCardgroup` and, on success, refetches the cards connection
 * for the destination cardgroup so the destination cardgroup immediately
 * reflects the merged cards.
 *
 * No `optimisticResponse`: the mutation can resolve to a typed
 * `MasterNotFoundError`, and Apollo does not reliably roll back optimistic
 * writes for typed GraphQL errors.
 */
export function useMergeFromCatalog(targetCardgroupId: string) {
  const apollo = useApolloClient();
  const refetchVariables = useMemo(() => cardsDefaultVars(targetCardgroupId), [targetCardgroupId]);

  const [mergeMasterCardgroup, { loading }] = useMutation(MergeMasterCardgroupMutation);

  const mergeFromCatalog = useCallback(
    async (masterCardgroupId: string): Promise<MergeFromCatalogOutcome> => {
      try {
        const result = await mergeMasterCardgroup({
          variables: {
            input: {
              masterCardgroupId,
              cardgroupId: targetCardgroupId,
            },
          },
        });
        const payload = result.data?.mergeMasterCardgroup;
        const typename = payload?.__typename ?? null;

        if (payload?.__typename === "MasterNotFoundError") {
          return { status: "not_found" };
        }
        if (payload?.__typename === "MergeMasterCardgroupSuccess") {
          try {
            await apollo.refetchQueries({
              include: [CardsByCardgroupConnectionDocument],
              onQueryUpdated: (observableQuery) => {
                const variables = observableQuery.options.variables as
                  | CardsByCardgroupConnectionQueryVariables
                  | undefined;
                if (!variables || variables.cardgroupId !== refetchVariables.cardgroupId) {
                  return false;
                }
                // Refetch with the query's own current variables so an active
                // search filter / page is preserved.
                return true;
              },
            });
          } catch (refetchErr) {
            // The merge already succeeded on the server; only the post-success
            // cache refresh failed. The cards list may be stale until the next
            // navigation. Do NOT downgrade the outcome to "rejected".
            console.warn("[useMergeFromCatalog] refetch after successful merge failed", {
              targetCardgroupId,
              name: refetchErr instanceof Error ? refetchErr.name : "unknown",
            });
          }
          return {
            status: "success",
            addedCount: payload.addedCount,
            updatedCount: payload.updatedCount,
          };
        }

        // Null payload, partial-response null bubble, or a future union variant.
        console.warn("[useMergeFromCatalog] unexpected mergeMasterCardgroup payload", {
          typename,
          targetCardgroupId,
        });
        return { status: "rejected" };
      } catch (err) {
        return classifyAndLogAuthOutcome(err, "useMergeFromCatalog", "mergeMasterCardgroup", {
          targetCardgroupId,
        });
      }
    },
    [apollo, mergeMasterCardgroup, refetchVariables, targetCardgroupId],
  );

  return { mergeFromCatalog, loading };
}
