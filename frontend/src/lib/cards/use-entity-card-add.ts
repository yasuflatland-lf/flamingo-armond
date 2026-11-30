"use client";

import type { OperationVariables } from "@apollo/client";
import { useApolloClient, useMutation } from "@apollo/client/react";
import type { TypedDocumentNode } from "@graphql-typed-document-node/core";
import { useCallback } from "react";
import { prependConnectionEdge } from "@/lib/apollo/connection-cache";
import {
  type CardFormValues,
  type CreateCardOutcome,
  cardMatchesSearch,
} from "./card-mutation-outcomes";

/** Connection variables every card connection shares (search-filter aware). */
export type CardConnectionVariables = OperationVariables & { search?: string | null };

/** Minimal node shape the cache writes + search predicate require. */
export type CardNodeLike = { id: string; front: string; back: string };

/** Classification of a create payload, produced by the typed wrapper. */
type CreateClassification<TNode extends CardNodeLike> =
  | { kind: "success"; node: TNode }
  | { kind: "duplicate"; message: string }
  | { kind: "unknown"; typename: string | null };

export interface EntityCardAddConfig<
  TConnData,
  TConnVars extends CardConnectionVariables,
  TConnKey extends keyof TConnData,
  TNode extends CardNodeLike,
  TCreateData,
  TCreateVars extends OperationVariables,
> {
  /** Log bracket tag, e.g. `"[useCardMutations]"`. */
  scope: string;
  /** Owner-id key used in structured log payloads, e.g. `"cardgroupId"`. */
  ownerLogKey: string;
  /** Operation name in the "unexpected <op> payload" warn, e.g. `"createCard"`. */
  createOpName: string;

  /** The connection query document, keyed for cache reads/writes. */
  connectionDocument: TypedDocumentNode<TConnData, TConnVars>;
  /** The connection field key on `TConnData`, e.g. `"cardsByCardgroupConnection"`. */
  connectionField: TConnKey;
  /** Edge `__typename`, e.g. `"CardEdge"`. */
  edgeTypename: string;
  /** Default connection vars factory, scoped by owner id. */
  defaultVars: (ownerId: string) => TConnVars;

  createDocument: TypedDocumentNode<TCreateData, TCreateVars>;
  buildCreateVariables: (ownerId: string, values: CardFormValues) => TCreateVars;
  classifyCreate: (data: TCreateData | null | undefined) => CreateClassification<TNode>;
}

/** Creates a card and updates any cached connections that should include it. */
export function useEntityCardAdd<
  TConnData,
  TConnVars extends CardConnectionVariables,
  TConnKey extends keyof TConnData,
  TNode extends CardNodeLike,
  TCreateData,
  TCreateVars extends OperationVariables,
>(
  config: EntityCardAddConfig<TConnData, TConnVars, TConnKey, TNode, TCreateData, TCreateVars>,
  { activeVariables }: { activeVariables?: TConnVars },
) {
  const apollo = useApolloClient();
  const [createMutation, { loading: creating, error: createError, reset: resetCreateCard }] =
    useMutation(config.createDocument);

  // Write a freshly-created card to the connection cached under `variables`.
  // No `buildColdConnection`: on a cold cache this no-ops and the page's own
  // `useQuery` owns populating the connection.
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
        return { status: "validation", field: "front", message: classified.message };
      }
      console.warn(`${config.scope} unexpected ${config.createOpName} payload`, {
        typename: classified.typename,
        [config.ownerLogKey]: ownerId,
      });
      return { status: "unexpected" };
    },
    [config, createMutation, activeVariables, writeCreatedToConnection],
  );

  return { createCard, creating, createError, resetCreateCard };
}
