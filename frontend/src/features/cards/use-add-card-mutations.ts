"use client";

import {
  type CardNodeLike,
  type EntityCardAddConfig,
  useEntityCardAdd,
} from "@/features/cards/use-entity-card-add";
import {
  CardsByCardgroupConnectionDocument,
  type CardsByCardgroupConnectionQuery,
  type CardsByCardgroupConnectionQueryVariables,
  type CreateCardMutation as CreateCardData,
  type CreateCardMutationVariables,
  type UpdateCardMutation as UpdateCardData,
  type UpdateCardMutationVariables,
} from "@/generated/graphql";
import { CreateCardMutation, cardsDefaultVars, UpdateCardMutation } from "./documents";

// Module scope keeps the config identity stable for memoized callbacks.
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

export function useAddCardMutations() {
  return useEntityCardAdd(CARD_ADD_CONFIG, {});
}
