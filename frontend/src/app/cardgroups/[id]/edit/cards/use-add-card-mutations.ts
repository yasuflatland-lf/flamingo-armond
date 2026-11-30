"use client";

import { CreateCardMutation, UpdateCardMutation } from "@/app/cardgroups/queries";
import {
  CardsByCardgroupConnectionDocument,
  type CardsByCardgroupConnectionQuery,
  type CardsByCardgroupConnectionQueryVariables,
  type CreateCardMutation as CreateCardData,
  type CreateCardMutationVariables,
  type UpdateCardMutation as UpdateCardData,
  type UpdateCardMutationVariables,
} from "@/generated/graphql";
import {
  type CardNodeLike,
  type EntityCardAddConfig,
  useEntityCardAdd,
} from "@/lib/cards/use-entity-card-add";
import { cardsDefaultVars } from "./queries";

/**
 * Static add and overwrite configuration shared with `useCardMutations`. Keeping it at
 * module scope preserves its identity for memoization.
 */
export const CARD_ADD_CONFIG = {
  scope: "[useCardMutations]",
  ownerLogKey: "cardgroupId",
  createOpName: "createCard",
  updateOpName: "updateCard",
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
      return {
        kind: "duplicate",
        existingCardId: payload.existingCardId,
        existingBack: payload.existingBack,
      };
    }
    return {
      kind: "unknown",
      typename: (payload as { __typename?: string } | null | undefined)?.__typename ?? null,
    };
  },
  updateDocument: UpdateCardMutation,
  buildOverwriteBackVariables: (id, back) => ({ id, input: { back } }),
  classifyUpdate: (data) => {
    const payload = data?.updateCard;
    if (payload?.__typename === "UpdateCardSuccess") {
      return { kind: "success" };
    }
    if (payload?.__typename === "InputValidationError") {
      return { kind: "validation", field: payload.field, message: payload.message };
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
  CreateCardMutationVariables,
  UpdateCardData,
  UpdateCardMutationVariables
>;

/**
 * Add and overwrite hook for the Learn sheet and standalone add page. Seeds the
 * cardgroup's default-vars connection and omits delete and undo mutations.
 */
export function useAddCardMutations() {
  return useEntityCardAdd(CARD_ADD_CONFIG, {});
}
