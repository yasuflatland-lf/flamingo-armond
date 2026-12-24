"use client";

import {
  defineEntityCardMutationsConfig,
  useEntityCardMutations,
} from "@/features/cards/use-entity-card-mutations";
import {
  AdminMasterCardsConnectionDocument,
  type AdminMasterCardsConnectionQueryVariables,
} from "@/generated/graphql";
import {
  AdminCreateMasterCard,
  AdminDeleteMasterCard,
  AdminDeleteMasterCards,
  AdminUpdateMasterCard,
  masterCardsDefaultVars,
} from "./queries";

const MASTER_CARD_MUTATIONS_CONFIG = defineEntityCardMutationsConfig({
  scope: "[useMasterCardMutations]",
  ownerLogKey: "masterId",
  createOpName: "adminCreateMasterCard",
  updateOpName: "adminUpdateMasterCard",
  connectionDocument: AdminMasterCardsConnectionDocument,
  connectionField: "adminMasterCardsConnection",
  edgeTypename: "MasterCardEdge",
  entityTypename: "MasterCard",
  defaultVars: masterCardsDefaultVars,
  createDocument: AdminCreateMasterCard,
  buildCreateVariables: (masterId, values) => ({
    input: { masterCardgroupId: masterId, front: values.front, back: values.back },
  }),
  classifyCreate: (data) => {
    const payload = data?.adminCreateMasterCard;
    if (payload?.__typename === "CreateMasterCardSuccess") {
      return { kind: "success", node: payload.masterCard };
    }
    if (payload?.__typename === "MasterCardDuplicateFrontError") {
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
  updateDocument: AdminUpdateMasterCard,
  buildOverwriteBackVariables: (id, back) => ({ id, input: { back } }),
  buildUpdateVariables: (id, values) => ({
    id,
    input: { front: values.front, back: values.back },
  }),
  classifyUpdate: (data) => {
    const payload = data?.adminUpdateMasterCard;
    if (payload?.__typename === "UpdateMasterCardSuccess") {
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
  deleteOneDocument: AdminDeleteMasterCard,
  extractDeleteOne: (data) => Boolean(data?.adminDeleteMasterCard),
  deleteManyDocument: AdminDeleteMasterCards,
  extractDeleteManyCount: (data) => data?.adminDeleteMasterCards,
});

export interface UseMasterCardMutationsInput {
  masterId: string;
  // Reuse the live query's variables object so cache updates target the active filter.
  queryVariables: AdminMasterCardsConnectionQueryVariables;
}

export function useMasterCardMutations({ masterId, queryVariables }: UseMasterCardMutationsInput) {
  return useEntityCardMutations(MASTER_CARD_MUTATIONS_CONFIG, {
    ownerId: masterId,
    queryVariables,
  });
}
