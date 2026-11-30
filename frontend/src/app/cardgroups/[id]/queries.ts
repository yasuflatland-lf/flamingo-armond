import { graphql } from "@/generated";

export const MergeMasterCardgroupMutation = graphql(`
  mutation MergeMasterCardgroup($input: MergeMasterCardgroupInput!) {
    mergeMasterCardgroup(input: $input) {
      __typename
      ... on MergeMasterCardgroupSuccess {
        cardgroup {
          id
          name
          updatedAt
        }
        addedCount
        updatedCount
      }
      ... on MasterNotFoundError {
        message
      }
    }
  }
`);

export const MergeMasterCardgroupPreviewQuery = graphql(`
  query MergeMasterCardgroupPreview($input: MergeMasterCardgroupInput!) {
    mergeMasterCardgroupPreview(input: $input) {
      __typename
      ... on MergeMasterCardgroupPreview {
        addedCount
        updatedCount
      }
      ... on MasterNotFoundError {
        message
      }
    }
  }
`);
