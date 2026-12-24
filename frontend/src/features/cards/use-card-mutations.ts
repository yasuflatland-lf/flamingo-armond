"use client";

import {
  defineEntityCardMutationsConfig,
  useEntityCardMutations,
} from "@/features/cards/use-entity-card-mutations";
import type { CardsByCardgroupConnectionQueryVariables } from "@/generated/graphql";
import { DeleteCardMutation, DeleteCardsMutation } from "./documents";
import { CARD_ADD_CONFIG } from "./use-add-card-mutations";

// Module scope keeps the config identity stable for memoized callbacks.
const CARD_MUTATIONS_CONFIG = defineEntityCardMutationsConfig({
  ...CARD_ADD_CONFIG,
  entityTypename: "Card",
  buildUpdateVariables: (id, values) => ({
    id,
    input: { front: values.front, back: values.back },
  }),
  deleteOneDocument: DeleteCardMutation,
  extractDeleteOne: (data) => Boolean(data?.deleteCard),
  deleteManyDocument: DeleteCardsMutation,
  extractDeleteManyCount: (data) => data?.deleteCards,
});

export interface UseCardMutationsInput {
  cardgroupId: string;
  // Reuse the live useQuery variables object so writes target the active search filter.
  queryVariables: CardsByCardgroupConnectionQueryVariables;
}

export function useCardMutations({ cardgroupId, queryVariables }: UseCardMutationsInput) {
  return useEntityCardMutations(CARD_MUTATIONS_CONFIG, {
    ownerId: cardgroupId,
    queryVariables,
  });
}
