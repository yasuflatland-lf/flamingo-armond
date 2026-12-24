"use client";

import { useApolloClient, useMutation } from "@apollo/client/react";
import { useCallback } from "react";
import {
  prependConnectionEdge,
  removeConnectionEdgeAcrossVariants,
} from "@/lib/apollo/connection-cache";
import type {
  MutationOutcome,
  UnexpectedPayload,
  ValidationFailure,
} from "@/lib/apollo/mutation-outcome";
import { runTypedMutation } from "@/lib/apollo/run-typed-mutation";
import type { MasterFormValues } from "./admin-master-form";
import {
  ADMIN_MASTERS_DEFAULT_VARS,
  AdminCreateMasterMutation,
  AdminDeleteMasterMutation,
  AdminMastersQuery,
  AdminPublishMasterMutation,
  AdminUnpublishMasterMutation,
  AdminUpdateMasterMutation,
} from "./queries";

export type CreateMasterOutcome = MutationOutcome<
  { id: string },
  ValidationFailure | UnexpectedPayload
>;
export type UpdateMasterOutcome = MutationOutcome<object, ValidationFailure | UnexpectedPayload>;
export type DeleteMasterOutcome = MutationOutcome;
export type PublishMasterOutcome = MutationOutcome<object, { status: "empty" } | UnexpectedPayload>;
export type UnpublishMasterOutcome = MutationOutcome<object, UnexpectedPayload>;

// Apollo may fail to roll back optimistic writes for typed GraphQL errors. See .claude/rules/pagination.md.
export function useMasterMutations() {
  const apolloClient = useApolloClient();

  const [runCreate, { loading: creating, reset: resetCreate }] = useMutation(
    AdminCreateMasterMutation,
    {
      update(cache, { data }) {
        if (data?.adminCreateMasterCardgroup?.__typename !== "CreateMasterCardgroupSuccess") return;
        const created = data.adminCreateMasterCardgroup.master;
        prependConnectionEdge(cache, {
          document: AdminMastersQuery,
          variables: ADMIN_MASTERS_DEFAULT_VARS,
          connectionField: "adminMasters",
          edgeTypename: "MasterCatalogEdge",
          node: created,
          buildColdConnection: () => ({
            __typename: "MasterCatalogConnection" as const,
            edges: [
              { __typename: "MasterCatalogEdge" as const, cursor: created.id, node: created },
            ],
            pageInfo: {
              __typename: "PageInfo" as const,
              hasNextPage: false,
              hasPreviousPage: false,
              startCursor: created.id,
              endCursor: created.id,
            },
            totalCount: 1,
          }),
        });
      },
    },
  );
  const [runUpdate, { loading: updating, reset: resetUpdate }] =
    useMutation(AdminUpdateMasterMutation);
  const [runDelete] = useMutation(AdminDeleteMasterMutation);
  const [runPublish] = useMutation(AdminPublishMasterMutation);
  const [runUnpublish] = useMutation(AdminUnpublishMasterMutation);

  const createMaster = useCallback(
    (values: MasterFormValues): Promise<CreateMasterOutcome> =>
      runTypedMutation({
        scope: "useMasterMutations",
        op: "createMaster",
        run: async () => {
          const result = await runCreate({ variables: { input: values } });
          return { payload: result.data?.adminCreateMasterCardgroup };
        },
        onPayload(payload): CreateMasterOutcome | undefined {
          if (payload.__typename === "InputValidationError") {
            return { status: "validation", field: payload.field, message: payload.message };
          }
          if (payload.__typename === "CreateMasterCardgroupSuccess") {
            return { status: "success", id: payload.master.id };
          }
        },
        unexpected: { status: "unexpected" },
      }),
    [runCreate],
  );

  const updateMaster = useCallback(
    (id: string, values: MasterFormValues): Promise<UpdateMasterOutcome> =>
      runTypedMutation({
        scope: "useMasterMutations",
        op: "updateMaster",
        extra: { masterId: id },
        run: async () => {
          const result = await runUpdate({ variables: { id, input: values } });
          return { payload: result.data?.adminUpdateMasterCardgroup };
        },
        onPayload(payload): UpdateMasterOutcome | undefined {
          if (payload.__typename === "InputValidationError") {
            return { status: "validation", field: payload.field, message: payload.message };
          }
          if (payload.__typename === "UpdateMasterCardgroupSuccess") {
            return { status: "success" };
          }
        },
        unexpected: { status: "unexpected" },
      }),
    [runUpdate],
  );

  const deleteMaster = useCallback(
    (id: string): Promise<DeleteMasterOutcome> =>
      runTypedMutation({
        scope: "useMasterMutations",
        op: "deleteMaster",
        extra: { masterId: id },
        run: async () => {
          const result = await runDelete({ variables: { id } });
          return { payload: result.data?.adminDeleteMasterCardgroup };
        },
        onPayload(payload): DeleteMasterOutcome | undefined {
          if (payload !== true) return undefined;
          removeConnectionEdgeAcrossVariants(apolloClient.cache, {
            connectionField: "adminMasters",
            entityTypename: "MasterCardgroup",
            id,
          });
          return { status: "success" };
        },
        unexpected: { status: "rejected" },
      }),
    [apolloClient, runDelete],
  );

  const publishMaster = useCallback(
    (id: string): Promise<PublishMasterOutcome> =>
      runTypedMutation({
        scope: "useMasterMutations",
        op: "publishMaster",
        extra: { masterId: id },
        run: async () => {
          const result = await runPublish({ variables: { id } });
          return { payload: result.data?.adminPublishMasterCardgroup };
        },
        onPayload(payload): PublishMasterOutcome | undefined {
          if (payload.__typename === "PublishMasterCardgroupSuccess") {
            return { status: "success" };
          }
          if (payload.__typename === "MasterCardgroupEmptyError") {
            return { status: "empty" };
          }
        },
        unexpected: { status: "unexpected" },
      }),
    [runPublish],
  );

  const unpublishMaster = useCallback(
    (id: string): Promise<UnpublishMasterOutcome> =>
      runTypedMutation({
        scope: "useMasterMutations",
        op: "unpublishMaster",
        extra: { masterId: id },
        run: async () => {
          const result = await runUnpublish({ variables: { id } });
          return { payload: result.data?.adminUnpublishMasterCardgroup };
        },
        onPayload(): UnpublishMasterOutcome | undefined {
          return { status: "success" };
        },
        unexpected: { status: "unexpected" },
      }),
    [runUnpublish],
  );

  return {
    createMaster,
    updateMaster,
    deleteMaster,
    publishMaster,
    unpublishMaster,
    creating,
    updating,
    resetCreate,
    resetUpdate,
  };
}
