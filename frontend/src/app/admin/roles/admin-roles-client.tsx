"use client";

import { Plus } from "lucide-react";
import { useTranslations } from "next-intl";
import { useCallback, useEffect, useState } from "react";
import { RoleForm } from "@/app/admin/roles/_components/role-form";
import { RoleListItem } from "@/app/admin/roles/_components/role-list-item";
import { ListingPageShell } from "@/components/layout/listing-page-shell";
import { AuthErrorBanner } from "@/components/ui/auth-error-banner";
import { Button } from "@/components/ui/button";
import { ErrorBanner } from "@/components/ui/error-banner";
import { FormSheet, useFormSheetClose } from "@/components/ui/form-sheet";
import { useFragment } from "@/generated/fragment-masking";
import { classifyBackendError, type MutationAuthKind } from "@/lib/apollo/errors";
import { liftGraphQLCodes } from "@/lib/apollo/graphql-errors";
import type { ValidationError } from "@/lib/apollo/mutation-outcome";
import { useBackendErrorText } from "@/lib/apollo/use-backend-error-text";
import { isSystemRoleName } from "@/lib/auth/roles";
import { useUndoDelete } from "@/lib/undo-delete";
import { useSheetEditTarget } from "@/lib/url/use-sheet-edit-target";
import { useSheetSearchParam } from "@/lib/url/use-sheet-search-param";
import { AdminRoleFieldsFragment } from "../users/queries";
import { AdminRoleQuery, type AdminRoleView } from "./queries";
import { useRoleMutations } from "./use-role-mutations";

type CreateError =
  | ({ kind: "validation" } & ValidationError)
  | { kind: "auth"; authError: MutationAuthKind }
  | { kind: "unexpected" };

type EditError =
  | ({ kind: "validation" } & ValidationError)
  | { kind: "systemRole" }
  | { kind: "auth"; authError: MutationAuthKind }
  | { kind: "unexpected" };

type Props = { initialRoles: AdminRoleView[] };

function CreateRoleSheetBody({
  submitting,
  validationError,
  authError,
  unexpectedPayloadError,
  onEdit,
  onDirtyChange,
  submit,
}: {
  submitting: boolean;
  validationError: ValidationError | null;
  authError: "unauthenticated" | "forbidden" | null;
  unexpectedPayloadError: string | null;
  onEdit: () => void;
  onDirtyChange: (dirty: boolean) => void;
  submit: (values: { name: string }) => Promise<void>;
}) {
  const t = useTranslations("Admin");
  const close = useFormSheetClose();

  return (
    <div>
      {authError ? (
        <AuthErrorBanner
          testId="admin-role-new-auth-error"
          message={authError === "unauthenticated" ? t("sessionExpired") : t("forbidden")}
          signInLabel={t("signInAgain")}
        />
      ) : null}
      {validationError ? (
        <ErrorBanner data-testid="admin-role-new-validation-error">
          {validationError.message}
        </ErrorBanner>
      ) : null}
      {unexpectedPayloadError ? (
        <ErrorBanner data-testid="admin-role-new-unexpected-payload-error">
          {unexpectedPayloadError}
        </ErrorBanner>
      ) : null}

      <RoleForm
        defaultValues={{ name: "" }}
        submit={submit}
        submitLabel={t("createRole")}
        submitting={submitting}
        onCancel={close}
        onDirtyChange={onDirtyChange}
        onEdit={onEdit}
      />
    </div>
  );
}

function EditRoleSheetBody({
  role,
  loading,
  submitting,
  validationError,
  authError,
  systemRoleError,
  unexpectedPayloadError,
  queryErrorBanner,
  onEdit,
  submit,
}: {
  role: AdminRoleView | null;
  loading: boolean;
  submitting: boolean;
  validationError: ValidationError | null;
  authError: "unauthenticated" | "forbidden" | null;
  systemRoleError: string | null;
  unexpectedPayloadError: string | null;
  queryErrorBanner: string | undefined;
  onEdit: () => void;
  submit: (values: { name: string }) => Promise<void>;
}) {
  const t = useTranslations("Admin");
  const tCommon = useTranslations("Common");
  const close = useFormSheetClose();

  if (!role) {
    return (
      <div className="space-y-4">
        {queryErrorBanner ? (
          <ErrorBanner>{queryErrorBanner}</ErrorBanner>
        ) : loading ? (
          <p className="text-sm text-muted-foreground">{t("loadingRole")}</p>
        ) : (
          <ErrorBanner data-testid="admin-role-edit-not-found">{t("roleNotFound")}</ErrorBanner>
        )}
      </div>
    );
  }

  const readOnly = isSystemRoleName(role.name);

  return (
    <div className="space-y-4">
      {queryErrorBanner ? <ErrorBanner>{queryErrorBanner}</ErrorBanner> : null}
      {readOnly ? (
        <div
          role="status"
          data-testid="admin-role-edit-system-banner"
          className="rounded-md border border-border bg-muted/30 p-3 text-sm text-muted-foreground"
        >
          {t("systemRoleBanner")}
        </div>
      ) : null}
      {authError ? (
        <AuthErrorBanner
          testId="admin-role-edit-auth-error"
          message={authError === "unauthenticated" ? t("sessionExpired") : t("forbidden")}
          signInLabel={t("signInAgain")}
        />
      ) : null}
      {validationError ? (
        <ErrorBanner data-testid="admin-role-edit-validation-error">
          {validationError.message}
        </ErrorBanner>
      ) : null}
      {systemRoleError ? (
        <ErrorBanner data-testid="admin-role-edit-system-role-error">{systemRoleError}</ErrorBanner>
      ) : null}
      {unexpectedPayloadError ? (
        <ErrorBanner data-testid="admin-role-edit-unexpected-payload-error">
          {unexpectedPayloadError}
        </ErrorBanner>
      ) : null}

      <RoleForm
        defaultValues={{ name: role.name }}
        submit={submit}
        submitLabel={tCommon("save")}
        submitting={submitting}
        readOnly={readOnly}
        onCancel={close}
        onEdit={onEdit}
      />
    </div>
  );
}

export function AdminRolesClient({ initialRoles }: Props) {
  const t = useTranslations("Admin");
  const tCommon = useTranslations("Common");
  const { bannerOf } = useBackendErrorText();
  const tValidation = useTranslations("Validation");
  const tNav = useTranslations("Nav");
  const [roles, setRoles] = useState<AdminRoleView[]>(initialRoles);
  const [createDirty, setCreateDirty] = useState(false);
  const [createError, setCreateError] = useState<CreateError | null>(null);
  const [editError, setEditError] = useState<EditError | null>(null);
  const [deleteError, setDeleteError] = useState<string | null>(null);

  const {
    createRole,
    updateRole,
    deleteRole,
    creating,
    updating,
    deleting,
    resetCreateRole,
    resetUpdateRole,
  } = useRoleMutations();
  const { scheduleDelete } = useUndoDelete();
  const { state, open, close } = useSheetSearchParam();
  const sheetMode = state.mode;
  const editId = state.mode === "edit" ? state.id : null;
  const editTarget = useSheetEditTarget({
    editId,
    document: AdminRoleQuery,
    fetchPolicy: "no-cache",
    select: (data) => data.role,
    logScope: "[admin/roles]",
  });

  const resetCreateSheetState = useCallback(() => {
    setCreateError(null);
    setCreateDirty(false);
    resetCreateRole();
  }, [resetCreateRole]);

  const resetEditSheetState = useCallback(() => {
    setEditError(null);
    resetUpdateRole();
  }, [resetUpdateRole]);

  useEffect(() => {
    setRoles(initialRoles);
  }, [initialRoles]);

  // biome-ignore lint/correctness/useExhaustiveDependencies: `sheetMode` is a trigger-only dependency; the effect resets derived state and does not reference it in its body.
  useEffect(() => {
    resetCreateSheetState();
  }, [resetCreateSheetState, sheetMode]);

  // biome-ignore lint/correctness/useExhaustiveDependencies: `editId` and `sheetMode` are trigger-only dependencies; the effect resets derived state and does not reference them in its body.
  useEffect(() => {
    resetEditSheetState();
  }, [editId, resetEditSheetState, sheetMode]);

  const editRole = useFragment(AdminRoleFieldsFragment, editTarget.target);
  const editQueryErrorBanner = bannerOf(editTarget.error, tCommon("somethingWentWrong"));

  function handleDelete(id: string) {
    const index = roles.findIndex((r) => r.id === id);
    const role = roles[index];
    if (!role) return;

    setDeleteError(null);
    setRoles((prev) => prev.filter((r) => r.id !== id));

    scheduleDelete({
      id,
      label: t("roleDeleted", { name: role.name }),
      optimisticRollback: () => {
        setRoles((prev) => [...prev.slice(0, index), role, ...prev.slice(index)]);
      },
      commitDelete: () => deleteRole(id),
      onCommitFailed: (err) => {
        const codes = liftGraphQLCodes(err);
        const kind = classifyBackendError(err);
        setDeleteError(
          kind === "forbidden"
            ? t("deleteRoleForbidden")
            : (bannerOf(err, tCommon("somethingWentWrong")) ?? tCommon("somethingWentWrong")),
        );
        if (kind === "unauthenticated") {
          console.warn("[admin/roles] deleteRole auth failure", { roleId: id, codes });
          return;
        }
        console.warn("[admin/roles] deleteRole rejected", {
          roleId: id,
          name: err instanceof Error ? err.name : "unknown",
          codes,
        });
      },
    });
  }

  async function handleCreateSubmit(values: { name: string }) {
    setCreateError(null);

    const outcome = await createRole(values);
    switch (outcome.status) {
      case "success":
        resetCreateSheetState();
        close({ refresh: true });
        return;
      case "validation":
        setCreateError({
          kind: "validation",
          field: outcome.field,
          message: tValidation("rejected"),
        });
        return;
      case "auth":
        setCreateError({ kind: "auth", authError: outcome.kind });
        return;
      case "unexpected":
      case "rejected":
        setCreateError({ kind: "unexpected" });
        return;
      default:
        outcome satisfies never;
    }
  }

  async function handleEditSubmit(values: { name: string }) {
    if (!editRole) return;

    setEditError(null);

    const outcome = await updateRole(editRole.id, values);
    switch (outcome.status) {
      case "success":
        resetEditSheetState();
        close({ refresh: true });
        return;
      case "validation":
        setEditError({
          kind: "validation",
          field: outcome.field,
          message: tValidation("rejected"),
        });
        return;
      case "systemRole":
        setEditError({ kind: "systemRole" });
        return;
      case "auth":
        setEditError({ kind: "auth", authError: outcome.kind });
        return;
      case "unexpected":
      case "rejected":
        setEditError({ kind: "unexpected" });
        return;
      default:
        outcome satisfies never;
    }
  }

  return (
    <ListingPageShell
      title={tNav("roles")}
      count={roles.length}
      countLabel={tCommon("totalCount", { count: roles.length })}
      primaryActions={
        <Button
          type="button"
          variant="brand"
          className="hidden md:inline-flex"
          data-testid="admin-roles-new-btn"
          onClick={() => open({ mode: "new" })}
        >
          <span>{t("newRole")}</span>
          <Plus aria-hidden="true" />
        </Button>
      }
    >
      {roles.length === 0 && !deleteError ? (
        <div
          className="flex flex-col items-center gap-3 py-8 text-center"
          data-testid="admin-roles-empty"
        >
          <p className="text-sm text-muted-foreground">{t("noRolesYet")}</p>
          <Button
            type="button"
            variant="brand"
            onClick={() => open({ mode: "new" })}
            data-testid="admin-roles-empty-cta"
          >
            <span>{t("newRole")}</span>
            <Plus aria-hidden="true" />
          </Button>
        </div>
      ) : (
        <ul className="space-y-3" data-testid="admin-roles-list">
          {deleteError ? (
            <li>
              <ErrorBanner data-testid="admin-roles-error">{deleteError}</ErrorBanner>
            </li>
          ) : null}
          {roles.map((role) => (
            <RoleListItem
              key={role.id}
              id={role.id}
              name={role.name}
              isSystem={isSystemRoleName(role.name)}
              busy={deleting}
              onEdit={(roleId) => open({ mode: "edit", id: roleId })}
              onDelete={handleDelete}
            />
          ))}
        </ul>
      )}

      <FormSheet
        title={t("newRole")}
        open={state.mode === "new"}
        onOpenChange={(nextOpen) => {
          if (!nextOpen) {
            resetCreateSheetState();
            close();
          }
        }}
        submitting={creating}
        dirty={createDirty}
        confirmOnDismiss
        size="sm"
      >
        {state.mode === "new" ? (
          <CreateRoleSheetBody
            submitting={creating}
            validationError={createError?.kind === "validation" ? createError : null}
            authError={createError?.kind === "auth" ? createError.authError : null}
            unexpectedPayloadError={
              createError?.kind === "unexpected" ? tCommon("somethingWentWrong") : null
            }
            onEdit={() => setCreateError((prev) => (prev?.kind === "auth" ? prev : null))}
            onDirtyChange={setCreateDirty}
            submit={handleCreateSubmit}
          />
        ) : null}
      </FormSheet>

      <FormSheet
        title={t("editRoleTitle")}
        open={state.mode === "edit"}
        onOpenChange={(nextOpen) => {
          if (!nextOpen) {
            resetEditSheetState();
            close();
          }
        }}
        submitting={updating || editTarget.loading}
        confirmOnDismiss={false}
        size="sm"
      >
        {state.mode === "edit" ? (
          <EditRoleSheetBody
            role={editRole}
            loading={editTarget.loading}
            submitting={updating}
            validationError={editError?.kind === "validation" ? editError : null}
            authError={editError?.kind === "auth" ? editError.authError : null}
            systemRoleError={editError?.kind === "systemRole" ? t("systemRoleBanner") : null}
            unexpectedPayloadError={
              editError?.kind === "unexpected" ? tCommon("somethingWentWrong") : null
            }
            queryErrorBanner={editQueryErrorBanner}
            onEdit={() => setEditError((prev) => (prev?.kind === "auth" ? prev : null))}
            submit={handleEditSubmit}
          />
        ) : null}
      </FormSheet>
    </ListingPageShell>
  );
}
