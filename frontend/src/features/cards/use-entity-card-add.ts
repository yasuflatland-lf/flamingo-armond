"use client";

import type { OperationVariables } from "@apollo/client";
import { useApolloClient, useMutation } from "@apollo/client/react";
import type { TypedDocumentNode } from "@graphql-typed-document-node/core";
import { useCallback } from "react";
import { prependConnectionEdge } from "@/lib/apollo/connection-cache";
import type { ValidationError } from "@/lib/apollo/mutation-outcome";
import {
  type CardFormValues,
  type CardMutationOutcome,
  type CreateCardOutcome,
  cardMatchesSearch,
} from "./card-mutation-outcomes";

export type CardConnectionVariables = OperationVariables & { search?: string | null };

export type CardNodeLike = { id: string; front: string; back: string };

type CreateClassification<TNode extends CardNodeLike> =
  | { kind: "success"; node: TNode }
  | { kind: "duplicate"; existingCardId: string; existingBack: string }
  | { kind: "unknown"; typename: string | null };

type UpdateClassification =
  | { kind: "success" }
  | ({ kind: "validation" } & ValidationError)
  | { kind: "unknown"; typename: string | null };

export interface EntityCardAddConfig<
  TConnData,
  TConnVars extends CardConnectionVariables,
  TConnKey extends keyof TConnData,
  TNode extends CardNodeLike,
  TCreateData,
  TCreateVars extends OperationVariables,
  TUpdateData,
  TUpdateVars extends OperationVariables,
> {
  scope: string;
  ownerLogKey: string;
  createOpName: string;
  updateOpName: string;

  connectionDocument: TypedDocumentNode<TConnData, TConnVars>;
  connectionField: TConnKey;
  edgeTypename: string;
  defaultVars: (ownerId: string) => TConnVars;

  createDocument: TypedDocumentNode<TCreateData, TCreateVars>;
  buildCreateVariables: (ownerId: string, values: CardFormValues) => TCreateVars;
  classifyCreate: (data: TCreateData | null | undefined) => CreateClassification<TNode>;

  updateDocument: TypedDocumentNode<TUpdateData, TUpdateVars>;
  buildOverwriteBackVariables: (id: string, back: string) => TUpdateVars;
  classifyUpdate: (data: TUpdateData | null | undefined) => UpdateClassification;
}

export function useEntityCardAdd<
  TConnData,
  TConnVars extends CardConnectionVariables,
  TConnKey extends keyof TConnData,
  TNode extends CardNodeLike,
  TCreateData,
  TCreateVars extends OperationVariables,
  TUpdateData,
  TUpdateVars extends OperationVariables,
>(
  config: EntityCardAddConfig<
    TConnData,
    TConnVars,
    TConnKey,
    TNode,
    TCreateData,
    TCreateVars,
    TUpdateData,
    TUpdateVars
  >,
  { activeVariables }: { activeVariables?: TConnVars },
) {
  const apollo = useApolloClient();
  const [createMutation, { loading: creating, error: createError, reset: resetCreateCard }] =
    useMutation(config.createDocument);
  const [overwriteMutation, { loading: overwriting }] = useMutation(config.updateDocument);

  // Let the page's `useQuery` populate a cold connection.
  const writeCreatedToConnection = useCallback(
    (node: TNode, variables: TConnVars) => {
      prependConnectionEdge(apollo.cache, {
        document: config.connectionDocument,
        variables,
        connectionField: config.connectionField,
        edgeTypename: config.edgeTypename,
        node,
      });
    },
    [apollo, config],
  );

  const createCard = useCallback(
    async (ownerId: string, values: CardFormValues): Promise<CreateCardOutcome> => {
      const result = await createMutation({
        variables: config.buildCreateVariables(ownerId, values),
      }).catch((error: unknown) => {
        console.error(`${config.scope} create rejection`, {
          name: error instanceof Error ? error.name : "unknown",
          [config.ownerLogKey]: ownerId,
        });
        return { status: "rejected", error } as const;
      });
      if ("status" in result) return result;

      const classified = config.classifyCreate(result.data);
      if (classified.kind === "success") {
        writeCreatedToConnection(classified.node, config.defaultVars(ownerId));
        if (
          typeof activeVariables?.search === "string" &&
          cardMatchesSearch(classified.node, activeVariables.search)
        ) {
          writeCreatedToConnection(classified.node, activeVariables);
        }
        return { status: "success" };
      }
      if (classified.kind === "duplicate") {
        return {
          status: "duplicate",
          existingCardId: classified.existingCardId,
          existingBack: classified.existingBack,
        };
      }
      console.warn(`${config.scope} unexpected ${config.createOpName} payload`, {
        typename: classified.typename,
        [config.ownerLogKey]: ownerId,
      });
      return { status: "unexpected" };
    },
    [config, createMutation, activeVariables, writeCreatedToConnection],
  );

  const overwriteBack = useCallback(
    async (cardId: string, back: string): Promise<CardMutationOutcome> => {
      // Apollo normalization by ID makes explicit cache writes unnecessary.
      const result = await overwriteMutation({
        variables: config.buildOverwriteBackVariables(cardId, back),
      }).catch((error: unknown) => {
        console.error(`${config.scope} overwrite rejection`, {
          name: error instanceof Error ? error.name : "unknown",
          cardId,
        });
        return { status: "rejected", error } as const;
      });
      if ("status" in result) return result;

      const classified = config.classifyUpdate(result.data);
      if (classified.kind === "success") return { status: "success" };
      if (classified.kind === "validation") {
        return { status: "validation", field: classified.field, message: classified.message };
      }
      console.warn(`${config.scope} unexpected ${config.updateOpName} payload`, {
        typename: classified.typename,
        cardId,
      });
      return { status: "unexpected" };
    },
    [config, overwriteMutation],
  );

  return { createCard, overwriteBack, creating, overwriting, createError, resetCreateCard };
}
