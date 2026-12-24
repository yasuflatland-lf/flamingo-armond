// @vitest-environment happy-dom
import { InMemoryCache } from "@apollo/client";
import { MockedProvider } from "@apollo/client/testing/react";
import { renderHook } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import {
  CatalogMasterCardsConnectionDocument,
  type CatalogMasterCardsConnectionQuery,
} from "@/generated/graphql";
import { EMPTY_PAGE_INFO } from "@/lib/pagination/empty-page-info";
import { IntlWrapper } from "@/test/render-with-intl";
import { catalogCardsDefaultVars } from "./queries";
import { useCatalogCardsConnection } from "./use-catalog-cards-connection";

function page(id: string): CatalogMasterCardsConnectionQuery["masterCardsConnection"] {
  return {
    __typename: "MasterCardConnection",
    edges: [
      {
        __typename: "MasterCardEdge",
        cursor: id,
        node: { __typename: "MasterCard", id, front: "front", back: "back" },
      },
    ],
    pageInfo: { ...EMPTY_PAGE_INFO, startCursor: id, endCursor: id },
    totalCount: 1,
  };
}

const masterCardgroupId = "deck-1";
const initialConnection = page("c-1");

function renderCards(cache = new InMemoryCache()) {
  return renderHook(
    () =>
      useCatalogCardsConnection({
        masterCardgroupId,
        initialConnection,
        searchQuery: null,
        fetchMoreErrorMessage: "Could not load more cards",
      }),
    {
      wrapper: ({ children }) => (
        <MockedProvider cache={cache}>
          <IntlWrapper>{children}</IntlWrapper>
        </MockedProvider>
      ),
    },
  );
}

describe("useCatalogCardsConnection", () => {
  it("replaces a cached list with the server page", () => {
    const cache = new InMemoryCache();
    const request = {
      query: CatalogMasterCardsConnectionDocument,
      variables: catalogCardsDefaultVars(masterCardgroupId),
    };
    cache.writeQuery({ ...request, data: { masterCardsConnection: page("c-9") } });
    const { result } = renderCards(cache);
    expect(result.current.edges).toEqual(initialConnection.edges);
    expect(cache.readQuery(request)).toEqual({ masterCardsConnection: initialConnection });
  });

  it("keeps queryVariables stable across rerenders with the same deck id", () => {
    const { result, rerender } = renderCards();
    const variables = result.current.queryVariables;
    expect(variables).toEqual(catalogCardsDefaultVars(masterCardgroupId));
    rerender();
    expect(result.current.queryVariables).toBe(variables);
  });
});
