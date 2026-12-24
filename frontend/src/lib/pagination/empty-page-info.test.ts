import { expect, it } from "vitest";
import { EMPTY_PAGE_INFO } from "./empty-page-info";

it("EMPTY_PAGE_INFO carries only the forward-pagination fields", () => {
  expect(Object.keys(EMPTY_PAGE_INFO).sort()).toEqual(["__typename", "endCursor", "hasNextPage"]);
});
