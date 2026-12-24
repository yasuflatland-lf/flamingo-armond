"use client";

import { Plus } from "lucide-react";
import { useRouter } from "next/navigation";
import { useTranslations } from "next-intl";
import { useCallback, useState } from "react";
import { toast } from "sonner";
import { AdminListSearch } from "@/components/admin/admin-list-search";
import { PaginatedListScreen } from "@/components/layout/paginated-list-screen";
import { Button } from "@/components/ui/button";
import { FormSheet } from "@/components/ui/form-sheet";
import { useHeaderTakeoverSearch } from "@/hooks/use-header-takeover-search";
import type { ValidationError } from "@/lib/apollo/mutation-outcome";
import {
  defineListConnectionConfig,
  useSearchableConnection,
} from "@/lib/pagination/use-searchable-connection";
import { adminMasterEditPath } from "@/lib/routes";
import { useSheetSearchParam } from "@/lib/url/use-sheet-search-param";
import { AdminMasterForm, type MasterFormValues } from "./admin-master-form";
import { AdminMasterRow } from "./admin-master-row";
import { AdminMastersSkeleton } from "./admin-masters-skeleton";
import { ADMIN_MASTERS_DEFAULT_VARS, AdminMastersQuery } from "./queries";
import { useMasterMutations } from "./use-master-mutations";

const ADMIN_MASTERS_CONNECTION_CONFIG = defineListConnectionConfig({
  document: AdminMastersQuery,
  connectionField: "adminMasters",
  defaultVars: ADMIN_MASTERS_DEFAULT_VARS,
  logScope: "[admin-masters]",
  surfaceBackendFetchMoreError: true,
  skeletonOnFirstLoadOnly: true,
});

export function AdminMastersClient() {
  const t = useTranslations("AdminMasters");
  const tValidation = useTranslations("Validation");
  const tCommon = useTranslations("Common");
  const router = useRouter();
  const search = useHeaderTakeoverSearch();
  const searchQuery = search.query;
  const [createDirty, setCreateDirty] = useState(false);
  const [createValidationError, setCreateValidationError] = useState<ValidationError | null>(null);
  const sheet = useSheetSearchParam();

  const connection = useSearchableConnection(ADMIN_MASTERS_CONNECTION_CONFIG, {
    searchQuery,
    fetchMoreErrorMessage: t("fetchMoreFailed"),
  });
  const { edges } = connection;

  const { createMaster, creating, resetCreate } = useMasterMutations();

  const handleCreate = useCallback(
    async (values: MasterFormValues) => {
      setCreateValidationError(null);
      const outcome = await createMaster(values);
      switch (outcome.status) {
        case "validation":
          setCreateValidationError({ field: outcome.field, message: tValidation("rejected") });
          return;
        case "success":
          toast.success(t("createSuccess"));
          setCreateDirty(false);
          router.push(adminMasterEditPath(outcome.id));
          return;
        case "auth":
          toast.error(outcome.kind === "forbidden" ? t("forbidden") : t("unauthenticated"));
          return;
        case "unexpected":
        case "rejected":
          toast.error(t("unexpectedError"));
          return;
        default:
          outcome satisfies never;
      }
    },
    [createMaster, router, t, tValidation],
  );

  const searchProps = { search, placeholder: t("searchPlaceholder"), ariaLabel: t("searchLabel") };
  const emptyState = (
    <p className="text-sm text-muted-foreground" data-testid="admin-masters-empty">
      {t("noMastersFound")}
    </p>
  );

  return (
    <PaginatedListScreen
      search={searchProps}
      desktopSearch={<AdminListSearch {...searchProps} />}
      title={t("title")}
      connection={connection}
      primaryActions={
        <Button
          type="button"
          variant="brand"
          className="hidden md:inline-flex"
          data-testid="admin-masters-new-btn"
          onClick={() => sheet.open({ mode: "new" })}
        >
          <span>{t("newMaster")}</span>
          <Plus aria-hidden="true" />
        </Button>
      }
      copy={{
        loadingMore: t("loadingMore"),
        viewForbidden: t("viewForbidden"),
        sessionExpired: t("sessionExpired"),
        signInAgain: t("pleaseSignInAgain"),
        retry: tCommon("retry"),
      }}
      firstLoad={{ mode: "page", skeleton: <AdminMastersSkeleton /> }}
      emptyState={emptyState}
      emptySearchState={emptyState}
      testIdPrefix="admin-masters"
    >
      {edges.length > 0 && (
        <ul className="space-y-3" data-testid="admin-masters-list">
          {edges.map((edge) => (
            <AdminMasterRow key={edge.cursor} master={edge.node} />
          ))}
        </ul>
      )}

      <FormSheet
        title={t("createMasterTitle")}
        open={sheet.state.mode === "new"}
        onOpenChange={(next) => {
          if (!next) {
            resetCreate();
            setCreateValidationError(null);
            setCreateDirty(false);
            sheet.close();
          }
        }}
        submitting={creating}
        dirty={createDirty}
        confirmOnDismiss
      >
        {sheet.state.mode === "new" ? (
          <AdminMasterForm
            mode="create"
            submitting={creating}
            submit={handleCreate}
            validationError={createValidationError}
            onDirtyChange={setCreateDirty}
          />
        ) : null}
      </FormSheet>
    </PaginatedListScreen>
  );
}
