import { graphql } from "@/generated";
import type { AdminRoleFieldsFragment } from "@/generated/graphql";

export type AdminRoleView = Omit<AdminRoleFieldsFragment, "__typename">;

export const AdminRoleQuery = graphql(`
  query AdminRole($id: ID!) {
    role(id: $id) {
      ...AdminRoleFields
    }
  }
`);

export const AdminCreateRoleMutation = graphql(`
  mutation AdminCreateRole($name: String!) {
    createRole(name: $name) {
      __typename
      ... on CreateRoleSuccess {
        role {
          ...AdminRoleFields
        }
      }
      ... on InputValidationError {
        field
        message
      }
    }
  }
`);

export const AdminUpdateRoleMutation = graphql(`
  mutation AdminUpdateRole($id: ID!, $name: String!) {
    updateRole(id: $id, name: $name) {
      __typename
      ... on UpdateRoleSuccess {
        role {
          ...AdminRoleFields
        }
      }
      ... on InputValidationError {
        field
        message
      }
      ... on CannotModifySystemRoleError {
        message
      }
    }
  }
`);

export const AdminDeleteRoleMutation = graphql(`
  mutation AdminDeleteRole($id: ID!) {
    deleteRole(id: $id)
  }
`);
