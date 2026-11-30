"use client";

import { CreateCardMutation } from "@/app/cardgroups/queries";
import {
  CardsByCardgroupConnectionDocument,
  type CardsByCardgroupConnectionQuery,
  type CardsByCardgroupConnectionQueryVariables,
  type CreateCardMutation as CreateCardData,
  type CreateCardMutationVariables,
} from "@/generated/graphql";
import {
  type CardNodeLike,
  type EntityCardAddConfig,
  useEntityCardAdd,
} from "@/lib/cards/use-entity-card-add";
import { cardsDefaultVars } from "./queries";

/**
 * Static create configuration shared with `useCardMutations`. Keeping it at
 * module scope preserves its identity for memoization.
 */
export const CARD_ADD_CONFIG = {
  scope: "[useCardMutations]",
  ownerLogKey: "cardgroupId",
  createOpName: "createCard",
  connectionDocument: CardsByCardgroupConnectionDocument,
  connectionField: "cardsByCardgroupConnection",
  edgeTypename: "CardEdge",
  defaultVars: cardsDefaultVars,
  createDocument: CreateCardMutation,
  buildCreateVariables: (cardgroupId, values) => ({
    input: { cardgroupId, front: values.front, back: values.back },
  }),
  classifyCreate: (data) => {
    const payload = data?.createCard;
    if (payload?.__typename === "CreateCardSuccess") {
      return { kind: "success", node: payload.card };
    }
    if (payload?.__typename === "CardDuplicateFrontError") {
      return { kind: "duplicate", message: payload.message };
    }
    return {
      kind: "unknown",
      typename: (payload as { __typename?: string } | null | undefined)?.__typename ?? null,
    };
  },
} satisfies EntityCardAddConfig<
  CardsByCardgroupConnectionQuery,
  CardsByCardgroupConnectionQueryVariables,
  "cardsByCardgroupConnection",
  CardNodeLike,
  CreateCardData,
  CreateCardMutationVariables
>;

/**
 * Create-only hook for callers such as the Learn sheet. Seeds only the
 * cardgroup's default-vars connection and omits delete and undo mutations.
 */
export function useAddCardMutations() {
  return useEntityCardAdd(CARD_ADD_CONFIG, {});
}
