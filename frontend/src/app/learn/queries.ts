import { graphql } from "@/generated";

export const LEARN_PAGE_LIMIT = 20;

export const LearnNextDueCardsQuery = graphql(`
  query LearnNextDueCards($cardgroupId: ID!, $limit: Int = 20) {
    learnNextDueCards(cardgroupId: $cardgroupId, limit: $limit) {
      id
      front
      back
      cefrLevel
      userCardState {
        due
        state
      }
      cardgroupId
    }
    me {
      learnDisplayMode
    }
  }
`);

export const PracticeTodaysCardsQuery = graphql(`
  query PracticeTodaysCards($cardgroupId: ID!, $limit: Int = 100) {
    practiceTodaysCards(cardgroupId: $cardgroupId, limit: $limit) {
      id
      front
      back
      cefrLevel
      userCardState {
        due
        state
      }
      cardgroupId
    }
  }
`);

export const HandleSwipeMutation = graphql(`
  mutation HandleSwipe($input: HandleSwipeInput!) {
    handleSwipe(input: $input) {
      __typename
      ... on HandleSwipeSuccess {
        counted
      }
      ... on InputValidationError {
        field
        message
      }
    }
  }
`);
