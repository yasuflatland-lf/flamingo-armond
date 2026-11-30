"use client";

import { useQuery } from "@apollo/client/react";
import { useTranslations } from "next-intl";
import { useCallback } from "react";
import { toast } from "sonner";
import { PaginatedAdminListScreen } from "@/components/admin/paginated-admin-list-screen";
import { ErrorBanner } from "@/components/ui/error-banner";
import { useFragment } from "@/generated/fragment-masking";
import type { AdminUsersQuery as AdminUsersQueryResult } from "@/generated/graphql";
import { useHeaderTakeoverSearch } from "@/hooks/use-header-takeover-search";
import {
  classifyQueryError,
  getBackendErrorBanner,
  type QueryErrorKind,
} from "@/lib/apollo/errors";
import {
  defineListConnectionConfig,
  useSearchableConnection,
} from "@/lib/pagination/use-searchable-connection";
import { useSheetEditTarget } from "@/lib/url/use-sheet-edit-target";
import { useSheetSearchParam } from "@/lib/url/use-sheet-search-param";
import { AdminUserProfileSheet } from "./admin-user-profile-sheet";
import { AdminUserRow } from "./admin-user-row";
import { AdminUsersSkeleton } from "./admin-users-skeleton";
import {
  ADMIN_USERS_DEFAULT_VARS,
  AdminRoleFieldsFragment,
  AdminRolesQuery,
  AdminUserFieldsFragment,
  AdminUserProfileFieldsFragment,
  AdminUserQuery,
  AdminUsersQuery,
} from "./queries";
import { useAdminUserMutations } from "./use-admin-user-mutations";

type Connection = AdminUsersQueryResult["users"];
type Edge = Connection["edges"][number];
const ADMIN_USERS_CONNECTION_CONFIG = defineListConnectionConfig({
  document: AdminUsersQuery,
  connectionField: "users",
  defaultVars: ADMIN_USERS_DEFAULT_VARS,
  logScope: "[admin-users]",
  surfaceBackendFetchMoreError: true,
  skeletonOnFirstLoadOnly: true,
});

function UserRowFromEdge({ edge, onEdit }: { edge: Edge; onEdit: (id: string) => void }) {
  const user = useFragment(AdminUserFieldsFragment, edge.node);
  const roles = useFragment(AdminRoleFieldsFragment, edge.node.roles);
  return <AdminUserRow user={{ ...user, roles }} onEdit={onEdit} />;
}

// Flatten the three-branch `classifyQueryError` result into a single banner
// string for the edit sheet. Returns null when there is no error.
function formatEditUserBannerError(
  kind: QueryErrorKind | null,
  editUserForbidden: string,
  unauthenticated: string,
): string | null {
  if (!kind) return null;
  switch (kind.kind) {
    case "forbidden":
      return editUserForbidden;
    case "unauthenticated":
      return unauthenticated;
    case "banner":
      return kind.message;
  }
}

export function AdminUsersClient() {
  const t = useTranslations("Admin");
  const tCommon = useTranslations("Common");
  const tNav = useTranslations("Nav");
  const search = useHeaderTakeoverSearch();
  const searchQuery = search.query;
  const sheet = useSheetSearchParam();

  const {
    edges,
    pageInfo,
    totalCount,
    initialLoading,
    fetchingMore,
    fetchMoreError,
    retryFetchMore,
    sentinelRef,
    queryError,
    refetch,
  } = useSearchableConnection(ADMIN_USERS_CONNECTION_CONFIG, {
    searchQuery,
    fetchMoreErrorMessage: t("fetchMoreFailed"),
  });
  const hasNextPage = pageInfo.hasNextPage;

  const { data: rolesData, error: rolesError } = useQuery(AdminRolesQuery, {
    fetchPolicy: "cache-first",
  });
  // Fan out into three render branches: forbidden, unauthenticated, banner.
  // See `classifyQueryError` for the source of the discriminated kinds.
  const queryErrorKind = classifyQueryError(queryError);

  const allRoles = useFragment(AdminRoleFieldsFragment, rolesData?.roles ?? []);
  const rolesBannerError = getBackendErrorBanner(rolesError);

  const editUserId = sheet.state.mode === "edit" ? sheet.state.id : null;
  const editTarget = useSheetEditTarget({
    editId: editUserId,
    document: AdminUserQuery,
    fetchPolicy: "network-only",
    select: (data) => data.adminUser,
    logScope: "[admin/users]",
  });
  const editUserFields = useFragment(AdminUserProfileFieldsFragment, editTarget.target);
  const editUserRoles = useFragment(AdminRoleFieldsFragment, editTarget.target?.roles ?? []);
  const sheetUser = editUserFields ? { ...editUserFields, roles: editUserRoles } : null;
  const editUserErrorKind = classifyQueryError(editTarget.error);
  const editUserBannerError = formatEditUserBannerError(
    editUserErrorKind,
    t("editUserForbidden"),
    t("unauthenticated"),
  );

  const { reload } = editTarget;
  const reloadEditedUser = useCallback(() => {
    void refetch();
    reload();
  }, [refetch, reload]);

  const { deleteUser } = useAdminUserMutations();

  // Deletes a user (mutation + cache eviction live in the hook), then toasts and
  // closes the sheet. Re-throws on failure so AdminUserProfileSheet's danger zone
  // can render the reason.
  const handleDeleteUser = useCallback(
    async (id: string) => {
      await deleteUser(id);
      toast.success(t("deleteUserSuccess"));
      sheet.close();
    },
    [deleteUser, t, sheet],
  );

  return (
    <PaginatedAdminListScreen
      search={{
        search,
        placeholder: t("searchPlaceholder"),
        ariaLabel: t("searchLabel"),
      }}
      title={tNav("users")}
      count={totalCount}
      countLabel={tCommon("totalCount", { count: totalCount })}
      queryErrorKind={queryErrorKind}
      errorCopy={{
        viewForbidden: t("viewForbidden"),
        sessionExpired: t("sessionExpired"),
        signInAgain: t("pleaseSignInAgain"),
        retry: tCommon("retry"),
      }}
      onRetry={refetch}
      queryErrorClassName="mb-4"
      isEmpty={edges.length === 0}
      emptyLabel={t("noUsersFound")}
      footer={{
        sentinelRef,
        fetchMoreError,
        onRetry: retryFetchMore,
        fetchingMore,
        hasNextPage,
        retryLabel: tCommon("retry"),
        loadingMoreLabel: t("loadingMore"),
      }}
      initialLoading={initialLoading}
      skeleton={<AdminUsersSkeleton />}
      testIdPrefix="admin-users"
    >
      {rolesBannerError && (
        <ErrorBanner className="mb-4" data-testid="admin-users-roles-error">
          {rolesBannerError}
        </ErrorBanner>
      )}

      {/* User list */}
      {edges.length > 0 && (
        <ul className="space-y-3" data-testid="admin-users-list">
          {edges.map((edge) => (
            <UserRowFromEdge
              key={edge.cursor}
              edge={edge}
              onEdit={(id) => sheet.open({ mode: "edit", id })}
            />
          ))}
        </ul>
      )}

      <AdminUserProfileSheet
        open={editUserId !== null}
        user={sheetUser}
        loading={editTarget.loading}
        allRoles={allRoles}
        queryError={editUserBannerError}
        onDismiss={() => sheet.close()}
        onSaved={() => sheet.close({ refresh: true })}
        onReloadRequested={reloadEditedUser}
        onDelete={handleDeleteUser}
      />
    </PaginatedAdminListScreen>
  );
}
