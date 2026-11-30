import { graphql } from "@/generated";

export const ValidateCardImportQuery = graphql(`
  query ValidateCardImport($input: ValidateCardImportInput!) {
    validateCardImport(input: $input) {
      valid
      parsedCards { front back line }
      errors { line message kind }
    }
  }
`);
