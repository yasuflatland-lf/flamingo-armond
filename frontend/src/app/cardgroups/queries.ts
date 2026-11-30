import { graphql } from "@/generated";

// Cardgroup queries

export const CardgroupQuery = graphql(`
  query Cardgroup($id: ID!) {
    cardgroup(id: $id) {
      id
      name
      updatedAt
    }
  }
`);

// Cardgroup mutations

export const CreateCardgroupMutation = graphql(`
  mutation CreateCardgroup($input: NewCardgroupInput!) {
    createCardgroup(input: $input) {
      __typename
      ... on CreateCardgroupSuccess {
        cardgroup {
          id
          name
          updatedAt
        }
      }
      ... on InputValidationError {
        field
        message
      }
      ... on CardgroupLimitReachedError {
        message
        limit
        current
      }
    }
  }
`);

export const UpdateCardgroupMutation = graphql(`
  mutation UpdateCardgroup($id: ID!, $input: UpdateCardgroupInput!) {
    updateCardgroup(id: $id, input: $input) {
      __typename
      ... on UpdateCardgroupSuccess {
        cardgroup {
          id
          name
          updatedAt
        }
      }
      ... on InputValidationError {
        field
        message
      }
    }
  }
`);

export const DeleteCardgroupMutation = graphql(`
  mutation DeleteCardgroup($id: ID!) {
    deleteCardgroup(id: $id)
  }
`);
