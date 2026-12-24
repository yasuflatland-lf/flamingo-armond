import { graphql } from "@/generated";
import type {
  AdminUserFieldsFragment as AdminUserFieldsData,
  AdminUserProfileFieldsFragment as AdminUserProfileFieldsData,
  AdminUsersQueryVariables,
} from "@/generated/graphql";
import { LIST_PAGE_SIZE } from "@/lib/pagination/page-size";
import type { AdminRoleView } from "../roles/queries";

export type AdminUserRowView = Omit<AdminUserFieldsData, "__typename">;

export type AdminUserProfileView = Omit<AdminUserProfileFieldsData, "__typename"> & {
  roles: AdminRoleView[];
};

export const ADMIN_USERS_DEFAULT_VARS: AdminUsersQueryVariables = {
  first: LIST_PAGE_SIZE,
  search: null,
};

export const AdminUserFieldsFragment = graphql(`
  fragment AdminUserFields on User {
    id
    displayName
    bio
    avatarUrl
    lastSignInAt
  }
`);

export const AdminUserProfileFieldsFragment = graphql(`
  fragment AdminUserProfileFields on User {
    id
    version
    displayName
    bio
  }
`);

export const AdminRoleFieldsFragment = graphql(`
  fragment AdminRoleFields on Role {
    id
    name
  }
`);

export const AdminUsersQuery = graphql(`
  query AdminUsers(
    $first: Int
    $after: ID
    $search: String
    $withTotalCount: Boolean! = true
  ) {
    users(first: $first, after: $after, search: $search) {
      edges {
        cursor
        node {
          ...AdminUserFields
        }
      }
      pageInfo {
        hasNextPage
        endCursor
      }
      totalCount @include(if: $withTotalCount)
    }
  }
`);

export const AdminUserQuery = graphql(`
  query AdminUser($id: ID!) {
    adminUser(id: $id) {
      ...AdminUserProfileFields
      roles {
        ...AdminRoleFields
      }
    }
  }
`);

export const AdminRolesQuery = graphql(`
  query AdminRoles {
    roles {
      ...AdminRoleFields
    }
  }
`);

export const AdminEditUserMutation = graphql(`
  mutation AdminEditUser(
    $id: ID!
    $expectedVersion: Int!
    $displayName: String
    $bio: String
    $roleIds: [ID!]!
  ) {
    adminEditUser(
      id: $id
      input: {
        expectedVersion: $expectedVersion
        displayName: $displayName
        bio: $bio
        roleIds: $roleIds
      }
    ) {
      __typename
      ... on AdminEditUserSuccess {
        user {
          ...AdminUserProfileFields
          roles {
            ...AdminRoleFields
          }
        }
      }
      ... on InputValidationError {
        field
        message
      }
      ... on CannotRevokeOwnAdminRoleError {
        message
      }
      ... on ConcurrentUpdateError {
        message
      }
    }
  }
`);

export const AdminDeleteUserMutation = graphql(`
  mutation AdminDeleteUser($id: ID!) {
    adminDeleteUser(id: $id)
  }
`);
