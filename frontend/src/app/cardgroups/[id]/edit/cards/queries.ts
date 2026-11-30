import { graphql } from "@/generated";

export const ImportCardsMutation = graphql(`
  mutation ImportCards($input: ImportCardsInput!) {
    importCards(input: $input) {
      inserted
      updated
      errors { line message kind }
    }
  }
`);
