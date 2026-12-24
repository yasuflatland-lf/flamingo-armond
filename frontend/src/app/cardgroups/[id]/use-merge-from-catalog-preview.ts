"use client";

import { useLazyQuery } from "@apollo/client/react";
import { useCallback } from "react";
import { runTypedMutation } from "@/lib/apollo/run-typed-mutation";
import { MergeMasterCardgroupPreviewQuery } from "./queries";
import type { MergeFromCatalogOutcome } from "./use-merge-from-catalog";

// Apollo v4 useLazyQuery can resolve with result.error on transport failure.
export function useMergeFromCatalogPreview(targetCardgroupId: string) {
  const [runPreview, { loading }] = useLazyQuery(MergeMasterCardgroupPreviewQuery, {
    fetchPolicy: "network-only",
  });

  const previewMerge = useCallback(
    (masterCardgroupId: string): Promise<MergeFromCatalogOutcome> =>
      runTypedMutation({
        scope: "useMergeFromCatalogPreview",
        op: "mergeMasterCardgroupPreview",
        extra: { targetCardgroupId },
        run: async () => {
          const result = await runPreview({
            variables: { input: { masterCardgroupId, cardgroupId: targetCardgroupId } },
          });
          return { payload: result.data?.mergeMasterCardgroupPreview, error: result.error };
        },
        onPayload(payload): MergeFromCatalogOutcome | undefined {
          if (payload.__typename === "MasterNotFoundError") {
            return { status: "not_found" };
          }
          if (payload.__typename === "MergeMasterCardgroupPreview") {
            return {
              status: "success",
              addedCount: payload.addedCount,
              updatedCount: payload.updatedCount,
            };
          }
        },
        unexpected: { status: "rejected" },
      }),
    [runPreview, targetCardgroupId],
  );

  return { previewMerge, loading };
}
