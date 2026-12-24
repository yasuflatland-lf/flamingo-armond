"use client";

import type { OperationVariables } from "@apollo/client";
import { useApolloClient, useMutation } from "@apollo/client/react";
import type { TypedDocumentNode } from "@graphql-typed-document-node/core";
import { useCallback, useState } from "react";
import {
  reinsertConnectionEdge,
  removeConnectionEdges,
  takeConnectionEdge,
} from "@/lib/apollo/connection-cache";
import { useUndoDelete } from "@/lib/undo-delete";
import type { CardFormValues, CardMutationOutcome } from "./card-mutation-outcomes";
import {
  type CardConnectionVariables,
  type CardNodeLike,
  type EntityCardAddConfig,
  useEntityCardAdd,
} from "./use-entity-card-add";

export interface EntityCardMutationsConfig<
  TConnData,
  TConnVars extends CardConnectionVariables,
  TConnKey extends keyof TConnData,
  TNode extends CardNodeLike,
  TCreateData,
  TCreateVars extends OperationVariables,
  TUpdateData,
  TUpdateVars extends OperationVariables,
  TDeleteOneData,
  TDeleteManyData,
> extends EntityCardAddConfig<
    TConnData,
    TConnVars,
    TConnKey,
    TNode,
    TCreateData,
    TCreateVars,
    TUpdateData,
    TUpdateVars
  > {
  entityTypename: string;

  buildUpdateVariables: (id: string, values: CardFormValues) => TUpdateVars;

  deleteOneDocument: TypedDocumentNode<TDeleteOneData, { id: string | number }>;
  extractDeleteOne: (data: TDeleteOneData | null | undefined) => boolean;

  deleteManyDocument: TypedDocumentNode<
    TDeleteManyData,
    { ids: Array<string | number> | string | number }
  >;
  extractDeleteManyCount: (data: TDeleteManyData | null | undefined) => number | null | undefined;
}

export interface UseEntityCardMutationsInput<TConnVars extends CardConnectionVariables> {
  ownerId: string;
  queryVariables: TConnVars;
}

// Contextual typing keeps classifier and builder callbacks fully type-checked.
export function defineEntityCardMutationsConfig<
  TConnData,
  TConnVars extends CardConnectionVariables,
  TConnKey extends keyof TConnData,
  TNode extends CardNodeLike,
  TCreateData,
  TCreateVars extends OperationVariables,
  TUpdateData,
  TUpdateVars extends OperationVariables,
  TDeleteOneData,
  TDeleteManyData,
>(
  config: EntityCardMutationsConfig<
    TConnData,
    TConnVars,
    TConnKey,
    TNode,
    TCreateData,
    TCreateVars,
    TUpdateData,
    TUpdateVars,
    TDeleteOneData,
    TDeleteManyData
  >,
): EntityCardMutationsConfig<
  TConnData,
  TConnVars,
  TConnKey,
  TNode,
  TCreateData,
  TCreateVars,
  TUpdateData,
  TUpdateVars,
  TDeleteOneData,
  TDeleteManyData
> {
  return config;
}

// Apollo does not reliably roll back optimistic writes for typed GraphQL errors.
// See .claude/rules/pagination.md.
export function useEntityCardMutations<
  TConnData,
  TConnVars extends CardConnectionVariables,
  TConnKey extends keyof TConnData,
  TNode extends CardNodeLike,
  TCreateData,
  TCreateVars extends OperationVariables,
  TUpdateData,
  TUpdateVars extends OperationVariables,
  TDeleteOneData,
  TDeleteManyData,
>(
  config: EntityCardMutationsConfig<
    TConnData,
    TConnVars,
    TConnKey,
    TNode,
    TCreateData,
    TCreateVars,
    TUpdateData,
    TUpdateVars,
    TDeleteOneData,
    TDeleteManyData
  >,
  input: UseEntityCardMutationsInput<TConnVars>,
) {
  const { ownerId, queryVariables } = input;
  const apollo = useApolloClient();
  const { scheduleDelete } = useUndoDelete();

  const {
    createCard: createForOwner,
    overwriteBack,
    overwriting,
    creating,
    createError,
    resetCreateCard,
  } = useEntityCardAdd(config, { activeVariables: queryVariables });
  // Apollo normalization by ID makes explicit cache writes unnecessary.
  const [updateMutation, { loading: updating, error: updateError }] = useMutation(
    config.updateDocument,
  );
  const [deleteOneMutation] = useMutation(config.deleteOneDocument);

  const [deleteManyMutation, { error: bulkDeleteError, loading: bulkDeleting }] = useMutation(
    config.deleteManyDocument,
    {
      update(cache, { data: bulkData }, { variables: mutationVars }) {
        const ids = mutationVars?.ids as string[] | undefined;
        if (!ids) return;
        const deletedCount = config.extractDeleteManyCount(bulkData);
        if (deletedCount == null) return;
        if (deletedCount === 0) return;
        removeConnectionEdges(cache, {
          document: config.connectionDocument,
          variables: queryVariables,
          connectionField: config.connectionField,
          entityTypename: config.entityTypename,
          ids,
          deletedCount,
        });
      },
    },
  );

  const [deleteRowError, setDeleteRowError] = useState<unknown>(null);

  const createCard = useCallback(
    (values: CardFormValues) => createForOwner(ownerId, values),
    [createForOwner, ownerId],
  );

  const updateCard = useCallback(
    async (id: string, values: CardFormValues): Promise<CardMutationOutcome> => {
      const result = await updateMutation({
        variables: config.buildUpdateVariables(id, values),
      }).catch((error: unknown) => {
        console.error(`${config.scope} update rejection`, {
          name: error instanceof Error ? error.name : "unknown",
          [config.ownerLogKey]: ownerId,
          cardId: id,
        });
        return { status: "rejected", error } as const;
      });
      if ("status" in result) return result;

      const classified = config.classifyUpdate(result.data);
      if (classified.kind === "success") {
        return { status: "success" };
      }
      if (classified.kind === "validation") {
        return { status: "validation", field: classified.field, message: classified.message };
      }
      console.warn(`${config.scope} unexpected ${config.updateOpName} payload`, {
        typename: classified.typename,
        cardId: id,
        [config.ownerLogKey]: ownerId,
      });
      return { status: "unexpected" };
    },
    [config, ownerId, updateMutation],
  );

  const deleteRow = useCallback(
    (cardId: string, label: string) => {
      const connection = {
        document: config.connectionDocument,
        variables: queryVariables,
        connectionField: config.connectionField,
      };
      const removed = takeConnectionEdge(apollo.cache, { ...connection, id: cardId });
      scheduleDelete({
        id: cardId,
        label,
        optimisticRollback: () => {
          if (removed) reinsertConnectionEdge(apollo.cache, { ...connection, removed });
          setDeleteRowError(null);
        },
        commitDelete: async () => {
          setDeleteRowError(null);
          const result = await deleteOneMutation({ variables: { id: cardId } });
          if (config.extractDeleteOne(result.data)) {
            apollo.cache.evict({
              id: apollo.cache.identify({ __typename: config.entityTypename, id: cardId }),
            });
            apollo.cache.gc();
          }
        },
        onCommitFailed: (err) => {
          setDeleteRowError(err);
        },
      });
    },
    [apollo, config, deleteOneMutation, queryVariables, scheduleDelete],
  );

  const deleteCards = useCallback(
    (ids: string[]) => deleteManyMutation({ variables: { ids } }),
    [deleteManyMutation],
  );

  return {
    createCard,
    overwriteBack,
    overwriting,
    updateCard,
    deleteRow,
    deleteCards,
    creating,
    updating,
    bulkDeleting,
    createError,
    updateError,
    bulkDeleteError,
    deleteRowError,
    resetCreateCard,
  };
}
