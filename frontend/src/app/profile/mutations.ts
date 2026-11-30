import { graphql } from "@/generated";

export const DeleteMyAccountMutation = graphql(`
  mutation DeleteMyAccount {
    deleteMyAccount
  }
`);

export const UpdateLearnDisplayModeMutation = graphql(`
  mutation UpdateLearnDisplayMode($mode: LearnDisplayMode!) {
    updateLearnDisplayMode(mode: $mode) {
      id
      learnDisplayMode
    }
  }
`);

export const UpdateNewCardRatioMutation = graphql(`
  mutation UpdateNewCardRatio($numerator: Int!, $denominator: Int!) {
    updateNewCardRatio(numerator: $numerator, denominator: $denominator) {
      id
      newCardRatio {
        numerator
        denominator
      }
    }
  }
`);
