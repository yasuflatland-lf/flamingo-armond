import type { PageInfo } from "@/generated/base-types";

// The generated base type avoids coupling this constant to a single operation's inline type.
export const EMPTY_PAGE_INFO: Pick<PageInfo, "__typename" | "hasNextPage" | "endCursor"> = {
  __typename: "PageInfo",
  hasNextPage: false,
  endCursor: null,
};
