import { graphql } from "@/generated";
import type { AdminMastersQueryVariables } from "@/generated/graphql";

/** Default page size for the admin masters connection. Keep in sync with cache reads. */
export const ADMIN_MASTERS_PAGE_SIZE = 20;

/** Shared cache key for the unfiltered list and the create mutation. */
export const ADMIN_MASTERS_DEFAULT_VARS: AdminMastersQueryVariables = {
  first: ADMIN_MASTERS_PAGE_SIZE,
  search: null,
};

export const AdminMastersQuery = graphql(`
  query AdminMasters(
    $first: Int
    $after: ID
    $search: String
  ) {
    adminMasters(
      first: $first
      after: $after
      search: $search
    ) {
      edges {
        cursor
        node {
          id
          name
          description
          version
          status
          isDefaultStarter
          sortOrder
          cardCount
        }
      }
      pageInfo {
        hasNextPage
        hasPreviousPage
        startCursor
        endCursor
      }
      totalCount
    }
  }
`);

export const AdminCreateMasterMutation = graphql(`
  mutation AdminCreateMaster($input: CreateMasterCardgroupInput!) {
    adminCreateMasterCardgroup(input: $input) {
      __typename
      ... on CreateMasterCardgroupSuccess {
        master {
          id
          name
          description
          version
          status
          isDefaultStarter
          sortOrder
          cardCount
        }
      }
      ... on InputValidationError {
        field
        message
      }
    }
  }
`);

export const AdminUpdateMasterMutation = graphql(`
  mutation AdminUpdateMaster($id: ID!, $input: UpdateMasterCardgroupInput!) {
    adminUpdateMasterCardgroup(id: $id, input: $input) {
      __typename
      ... on UpdateMasterCardgroupSuccess {
        master {
          id
          name
          description
          version
          status
          isDefaultStarter
          sortOrder
          cardCount
        }
      }
      ... on InputValidationError {
        field
        message
      }
    }
  }
`);

export const AdminPublishMasterMutation = graphql(`
  mutation AdminPublishMaster($id: ID!) {
    adminPublishMasterCardgroup(id: $id) {
      __typename
      ... on PublishMasterCardgroupSuccess {
        master {
          id
          name
          description
          version
          status
          isDefaultStarter
          sortOrder
          cardCount
        }
      }
      ... on MasterCardgroupEmptyError {
        message
      }
    }
  }
`);

export const AdminUnpublishMasterMutation = graphql(`
  mutation AdminUnpublishMaster($id: ID!) {
    adminUnpublishMasterCardgroup(id: $id) {
      id
      name
      description
      version
      status
      isDefaultStarter
      sortOrder
      cardCount
    }
  }
`);

export const AdminDeleteMasterMutation = graphql(`
  mutation AdminDeleteMaster($id: ID!) {
    adminDeleteMasterCardgroup(id: $id)
  }
`);
