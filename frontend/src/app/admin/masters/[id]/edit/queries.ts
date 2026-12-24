import { graphql } from "@/generated";
import type { AdminMasterQuery } from "@/generated/graphql";

export const AdminMasterQueryDocument = graphql(`
  query AdminMaster($id: ID!) {
    adminMaster(id: $id) {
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

export type AdminMasterDeck = NonNullable<AdminMasterQuery["adminMaster"]>;
