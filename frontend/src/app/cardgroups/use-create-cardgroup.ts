"use client";

import { useMutation } from "@apollo/client/react";
import { useCallback } from "react";
import { prependMyCardgroupEdge } from "@/features/cardgroups/cache";
import { type CardgroupLimitReached, toCardgroupLimitReached } from "@/features/cardgroups/quota";
import type {
  MutationOutcome,
  UnexpectedPayload,
  ValidationFailure,
} from "@/lib/apollo/mutation-outcome";
import { runTypedMutation } from "@/lib/apollo/run-typed-mutation";
import { CreateCardgroupMutation } from "./queries";

export type CreateCardgroupOutcome = MutationOutcome<
  { cardgroupId: string },
  ValidationFailure | CardgroupLimitReached | UnexpectedPayload
>;

// Apollo can fail to roll back optimistic writes for typed GraphQL errors.
// See .claude/rules/pagination.md.
export function useCreateCardgroup() {
  const [createCardgroup, { loading }] = useMutation(CreateCardgroupMutation, {
    update(cache, { data }) {
      if (data?.createCardgroup?.__typename !== "CreateCardgroupSuccess") return;
      prependMyCardgroupEdge(cache, data.createCardgroup.cardgroup);
    },
  });

  const create = useCallback(
    (name: string): Promise<CreateCardgroupOutcome> =>
      runTypedMutation({
        scope: "useCreateCardgroup",
        op: "createCardgroup",
        run: async () => {
          const result = await createCardgroup({ variables: { input: { name } } });
          return { payload: result.data?.createCardgroup };
        },
        onPayload(payload): CreateCardgroupOutcome | undefined {
          if (payload.__typename === "InputValidationError") {
            return { status: "validation", field: payload.field, message: payload.message };
          }
          if (payload.__typename === "CardgroupLimitReachedError") {
            return toCardgroupLimitReached(payload);
          }
          if (payload.__typename === "CreateCardgroupSuccess") {
            return { status: "success", cardgroupId: payload.cardgroup.id };
          }
        },
        unexpected: { status: "unexpected" },
      }),
    [createCardgroup],
  );

  return { create, loading };
}
