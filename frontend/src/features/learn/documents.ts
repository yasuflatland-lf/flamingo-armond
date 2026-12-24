import { graphql } from "@/generated";

export const SetLastViewedCardgroupMutation = graphql(`
  mutation SetLastViewedCardgroup($cardgroupId: ID!) {
    setLastViewedCardgroup(cardgroupId: $cardgroupId) {
      __typename
      ... on SetLastViewedCardgroupSuccess {
        user {
          id
          lastViewedCardgroup {
            id
          }
        }
      }
      ... on InputValidationError {
        __typename
      }
    }
  }
`);

export const LastViewedCardgroupFieldsFragment = graphql(`
  fragment LastViewedCardgroupFields on User {
    lastViewedCardgroup {
      id
    }
  }
`);
