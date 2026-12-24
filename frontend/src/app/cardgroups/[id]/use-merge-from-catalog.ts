"use client";

import { useApolloClient, useMutation } from "@apollo/client/react";
import { useCallback, useMemo } from "react";
import { cardsDefaultVars } from "@/features/cards/documents";
import {
  CardsByCardgroupConnectionDocument,
  type CardsByCardgroupConnectionQueryVariables,
} from "@/generated/graphql";
import type { MutationOutcome } from "@/lib/apollo/mutation-outcome";
import { runTypedMutation } from "@/lib/apollo/run-typed-mutation";
import { MergeMasterCardgroupMutation } from "./queries";

export type MergeFromCatalogOutcome = MutationOutcome<
  { addedCount: number; updatedCount: number },
  { status: "not_found" }
>;

// Apollo may not roll back optimistic writes for typed errors like MasterNotFoundError.
export function useMergeFromCatalog(targetCardgroupId: string) {
  const apollo = useApolloClient();
  const refetchVariables = useMemo(() => cardsDefaultVars(targetCardgroupId), [targetCardgroupId]);

  const [mergeMasterCardgroup, { loading }] = useMutation(MergeMasterCardgroupMutation);

  const mergeFromCatalog = useCallback(
    (masterCardgroupId: string): Promise<MergeFromCatalogOutcome> =>
      runTypedMutation({
        scope: "useMergeFromCatalog",
        op: "mergeMasterCardgroup",
        extra: { targetCardgroupId },
        run: async () => {
          const result = await mergeMasterCardgroup({
            variables: {
              input: {
                masterCardgroupId,
                cardgroupId: targetCardgroupId,
              },
            },
          });
          return { payload: result.data?.mergeMasterCardgroup };
        },
        onPayload: async (payload): Promise<MergeFromCatalogOutcome | undefined> => {
          if (payload.__typename === "MasterNotFoundError") {
            return { status: "not_found" };
          }
          if (payload.__typename === "MergeMasterCardgroupSuccess") {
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
                  // Keep the active search filter and page.
                  return true;
                },
              });
            } catch (refetchErr) {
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
        },
        unexpected: { status: "rejected" },
      }),
    [apollo, mergeMasterCardgroup, refetchVariables, targetCardgroupId],
  );

  return { mergeFromCatalog, loading };
}
