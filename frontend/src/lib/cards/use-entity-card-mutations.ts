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

/** Classification of an update payload, produced by the typed wrapper. */
type UpdateClassification =
  | { kind: "success" }
  | { kind: "validation"; field: string; message: string }
  | { kind: "unknown"; typename: string | null };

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
> extends EntityCardAddConfig<TConnData, TConnVars, TConnKey, TNode, TCreateData, TCreateVars> {
  /** Operation name in the "unexpected <op> payload" warn, e.g. `"updateCard"`. */
  updateOpName: string;
  /** Entity `__typename`, e.g. `"Card"`, used to evict the normalized entry. */
  entityTypename: string;

  updateDocument: TypedDocumentNode<TUpdateData, TUpdateVars>;
  buildUpdateVariables: (id: string, values: CardFormValues) => TUpdateVars;
  classifyUpdate: (data: TUpdateData | null | undefined) => UpdateClassification;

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
  /**
   * The connection's active query variables (search-filter-aware). MUST be the
   * same object the live `useQuery` is keyed on so cache reads/writes land on
   * the right entry under any active search filter.
   * See docs/pagination/optimistic-rollback-cache-key.md.
   */
  queryVariables: TConnVars;
}

/**
 * Identity helper that supplies the contextual type for a config literal so the
 * wrapper's classifier/builder callbacks are fully type-checked, while keeping
 * the config a stable module constant. Prefer calling this WITHOUT explicit type
 * arguments and let inference resolve the params from the documents; supply
 * explicit type arguments only if `tsc` cannot infer one.
 */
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

/**
 * Generic owner of the four card mutations (create / update / per-row delete /
 * bulk delete) and every Apollo cache write they perform, shared by the cards
 * and master-cards screens via thin typed wrappers. The wrapper supplies a
 * static `config` (documents, typenames, classifiers); this hook owns the
 * orchestration, the per-row optimistic removal and rollback, the undo-delete wiring, and
 * the structured logging.
 *
 * No `optimisticResponse`: typed errors (…DuplicateFrontError,
 * InputValidationError, UNAUTHENTICATED, FORBIDDEN) can fail these mutations and
 * Apollo does not reliably roll back optimistic writes for typed GraphQL errors
 * — see .claude/rules/pagination.md.
 */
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
    creating,
    createError,
    resetCreateCard,
  } = useEntityCardAdd(config, { activeVariables: queryVariables });
  // Updates propagate automatically via Apollo cache normalization (entity has id).
  const [updateMutation, { loading: updating, error: updateError }] = useMutation(
    config.updateDocument,
  );
  // scheduleDelete (5s undo window) fires the per-row mutation imperatively.
  const [deleteOneMutation] = useMutation(config.deleteOneDocument);

  const [deleteManyMutation, { error: bulkDeleteError, loading: bulkDeleting }] = useMutation(
    config.deleteManyDocument,
    {
      // queryVariables matches the live cache entry under any active search filter.
      // See docs/pagination/optimistic-rollback-cache-key.md.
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

  // Per-row delete commit error — surfaced after the 5s undo window elapses and
  // the DELETE mutation rejects. Stored as the raw error so the client derives
  // the localized banner copy; persists across mutation calls. See
  // docs/pagination/do-not-reuse-mutation-error-state.md.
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

  // Per-row delete: remove one edge and schedule DELETE with a 5s undo
  // window. See docs/pagination/optimistic-rollback-cache-key.md for the
  // queryVariables rule. `label` is the caller-supplied (localized) toast title.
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
