"use client";

import { NetworkStatus } from "@apollo/client";
import { useQuery } from "@apollo/client/react";
import { useTranslations } from "next-intl";
import { useCallback, useMemo } from "react";
import { toast } from "sonner";
import { PaginatedAdminListScreen } from "@/components/admin/paginated-admin-list-screen";
import { ErrorBanner } from "@/components/ui/error-banner";
import { useFragment } from "@/generated/fragment-masking";
import type {
  AdminUsersQuery as AdminUsersQueryResult,
  AdminUsersQueryVariables,
} from "@/generated/graphql";
import { useHeaderTakeoverSearch } from "@/hooks/use-header-takeover-search";
import {
  classifyQueryError,
  getBackendErrorBanner,
  type QueryErrorKind,
} from "@/lib/apollo/errors";
import { EMPTY_PAGE_INFO } from "@/lib/pagination/empty-page-info";
import { makeMergeConnection } from "@/lib/pagination/make-merge-connection";
import { useConnectionPagination } from "@/lib/pagination/use-connection-pagination";
import { useSheetEditTarget } from "@/lib/url/use-sheet-edit-target";
import { useSheetSearchParam } from "@/lib/url/use-sheet-search-param";
import { AdminUserProfileSheet } from "./admin-user-profile-sheet";
import { AdminUserRow } from "./admin-user-row";
import { AdminUsersSkeleton } from "./admin-users-skeleton";
import {
  ADMIN_USERS_PAGE_SIZE,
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
type PageInfo = Connection["pageInfo"];

// Render fallback for useConnectionPagination before the first query resolves.
// Admin users has no SSR seed, so this is the initial render value; it keeps the
// empty-edges shape the inline implementation used (`?? []`).
const USERS_INITIAL = {
  edges: [] as Edge[],
  pageInfo: EMPTY_PAGE_INFO,
  totalCount: 0,
};

// Concatenate the next page's edges onto the cached users connection. A
// module-level constant so the reducer identity useConnectionPagination
// memoizes on stays stable across renders.
const mergeUsersConnection = makeMergeConnection<AdminUsersQueryResult>("users");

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

  // The cache key is { first, search }; memoize on searchQuery so the hook's
  // useQuery does not re-subscribe on unrelated re-renders.
  const queryVariables = useMemo<AdminUsersQueryVariables>(
    () => ({ first: ADMIN_USERS_PAGE_SIZE, search: searchQuery }),
    [searchQuery],
  );

  const {
    edges,
    pageInfo,
    totalCount,
    networkStatus,
    fetchingMore,
    fetchMoreError,
    retryFetchMore,
    sentinelRef,
    queryError,
    refetch,
  } = useConnectionPagination<AdminUsersQueryResult, AdminUsersQueryVariables, Edge, PageInfo>({
    document: AdminUsersQuery,
    variables: queryVariables,
    searchQuery,
    selectConnection: (data) => data?.users,
    buildFetchMoreVariables: (after, search) => ({
      first: ADMIN_USERS_PAGE_SIZE,
      after,
      search,
    }),
    mergeConnection: mergeUsersConnection,
    initial: USERS_INITIAL,
    resolveFetchMoreError: (err) => getBackendErrorBanner(err) ?? t("fetchMoreFailed"),
    logScope: "[admin-users]",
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

  // Show the full-page skeleton only on the very first load (NetworkStatus.loading = 1).
  // Refetch and setVariables must not re-trigger the skeleton — a refetch mid-session
  // (e.g. after ConcurrentUpdateError) would unmount the open sheet and lose any banner.
  const initialLoading = networkStatus === NetworkStatus.loading && edges.length === 0;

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
