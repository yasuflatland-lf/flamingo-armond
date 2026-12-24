import { graphql } from "@/generated";
import type { AdminMastersQueryVariables } from "@/generated/graphql";
import { LIST_PAGE_SIZE } from "@/lib/pagination/page-size";

export const ADMIN_MASTERS_DEFAULT_VARS: AdminMastersQueryVariables = {
  first: LIST_PAGE_SIZE,
  search: null,
};

export const AdminMastersQuery = graphql(`
  query AdminMasters(
    $first: Int
    $after: ID
    $search: String
    $withTotalCount: Boolean! = true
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
          status
          isDefaultStarter
          sortOrder
          cardCount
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

export const AdminCreateMasterMutation = graphql(`
  mutation AdminCreateMaster($input: CreateMasterCardgroupInput!) {
    adminCreateMasterCardgroup(input: $input) {
      __typename
      ... on CreateMasterCardgroupSuccess {
        master {
          id
          name
          description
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
