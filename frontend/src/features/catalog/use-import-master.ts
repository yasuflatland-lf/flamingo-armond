"use client";

import { useMutation } from "@apollo/client/react";
import { useCallback } from "react";
import { prependMyCardgroupEdge } from "@/features/cardgroups/cache";
import { type CardgroupLimitReached, toCardgroupLimitReached } from "@/features/cardgroups/quota";
import type { MutationOutcome } from "@/lib/apollo/mutation-outcome";
import { runTypedMutation } from "@/lib/apollo/run-typed-mutation";
import { ImportMasterCardgroupMutation } from "./documents";

// MasterNotFoundError.message could reveal a draft or echo user input. Never expose it.
export type ImportMasterOutcome = MutationOutcome<
  { cardgroupId: string; cardgroupName: string },
  { status: "not_found" } | CardgroupLimitReached
>;

export type ImportMasterSuccess = Extract<ImportMasterOutcome, { status: "success" }>;

// Apollo may fail to roll back optimistic writes for typed errors. See .claude/rules/pagination.md.
export function useImportMaster() {
  const [importMaster, { loading }] = useMutation(ImportMasterCardgroupMutation, {
    update(cache, { data }) {
      if (data?.importMasterCardgroup?.__typename !== "ImportMasterCardgroupSuccess") return;
      prependMyCardgroupEdge(cache, data.importMasterCardgroup.cardgroup);
    },
  });

  const importMasterCardgroup = useCallback(
    (masterCardgroupId: string): Promise<ImportMasterOutcome> =>
      runTypedMutation({
        scope: "useImportMaster",
        op: "importMasterCardgroup",
        run: async () => {
          const result = await importMaster({ variables: { masterCardgroupId } });
          return { payload: result.data?.importMasterCardgroup };
        },
        onPayload(payload): ImportMasterOutcome | undefined {
          if (payload.__typename === "MasterNotFoundError") {
            return { status: "not_found" };
          }
          if (payload.__typename === "CardgroupLimitReachedError") {
            return toCardgroupLimitReached(payload);
          }
          if (payload.__typename === "ImportMasterCardgroupSuccess") {
            return {
              status: "success",
              cardgroupId: payload.cardgroup.id,
              cardgroupName: payload.cardgroup.name,
            };
          }
        },
        unexpected: { status: "rejected" },
      }),
    [importMaster],
  );

  return { importMasterCardgroup, loading };
}
