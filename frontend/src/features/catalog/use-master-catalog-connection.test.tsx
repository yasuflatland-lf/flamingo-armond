// @vitest-environment happy-dom
import { NetworkStatus } from "@apollo/client";
import { MockLink } from "@apollo/client/testing";
import { MockedProvider } from "@apollo/client/testing/react";
import { act, renderHook, waitFor } from "@testing-library/react";
import { GraphQLError } from "graphql";
import type { ReactNode } from "react";
import { describe, expect, it, vi } from "vitest";
import { MasterCatalogDocument, type MasterCatalogQueryVariables } from "@/generated/graphql";
import { IntlWrapper } from "@/test/render-with-intl";
import { CATALOG_DEFAULT_VARS } from "./documents";
import {
  type UseMasterCatalogConnectionInput,
  useMasterCatalogConnection,
} from "./use-master-catalog-connection";

const input = {
  searchQuery: null,
  logScope: "[catalog]",
  fetchMoreErrorMessage: "Could not load more decks",
};
const nextVariables = { ...CATALOG_DEFAULT_VARS, after: "cursor-1", withTotalCount: false };

function firstPage(variables: MasterCatalogQueryVariables): MockLink.MockedResponse {
  return {
    request: { query: MasterCatalogDocument, variables },
    delay: 0,
    result: {
      data: {
        masterCatalog: {
          __typename: "MasterCatalogConnection",
          edges: [],
          pageInfo: {
            __typename: "PageInfo",
            hasNextPage: true,
            hasPreviousPage: false,
            startCursor: null,
            endCursor: "cursor-1",
          },
          totalCount: 1,
        },
      },
    },
  };
}

function renderCatalog(options: UseMasterCatalogConnectionInput, mocks: MockLink.MockedResponse[]) {
  const link = new MockLink(mocks);
  const request = vi.spyOn(link, "request");
  const { result, rerender } = renderHook(useMasterCatalogConnection, {
    initialProps: options,
    wrapper: ({ children }: { children: ReactNode }) => (
      <MockedProvider link={link}>
        <IntlWrapper>{children}</IntlWrapper>
      </MockedProvider>
    ),
  });
  return { result, request, rerender };
}

describe("useMasterCatalogConnection", () => {
  it("queries with the SSR seed variables for a null search", async () => {
    const { result } = renderCatalog(input, [firstPage(CATALOG_DEFAULT_VARS)]);
    await waitFor(() => expect(result.current.totalCount).toBe(1));
    expect(result.current.queryVariables).toBe(CATALOG_DEFAULT_VARS);
  });

  it("queries with the search term and default page size", async () => {
    const variables = { ...CATALOG_DEFAULT_VARS, search: "x" };
    const { result } = renderCatalog({ ...input, searchQuery: "x" }, [firstPage(variables)]);
    await waitFor(() => expect(result.current.totalCount).toBe(1));
  });

  it("shows the supplied fetchMore message instead of the backend message", async () => {
    const backendError = vi.fn(() => ({
      errors: [new GraphQLError("backend detail", { extensions: { code: "INTERNAL" } })],
    }));
    const { result } = renderCatalog(input, [
      firstPage(CATALOG_DEFAULT_VARS),
      {
        request: { query: MasterCatalogDocument, variables: nextVariables },
        delay: 0,
        result: backendError,
      },
    ]);
    await waitFor(() => expect(result.current.pageInfo.hasNextPage).toBe(true));
    act(() => result.current.retryFetchMore());
    await waitFor(() => expect(result.current.fetchMoreError).toBe(input.fetchMoreErrorMessage));
    expect(backendError).toHaveBeenCalledOnce();
  });

  it("skips the query when inactive", async () => {
    const { request } = renderCatalog({ ...input, skip: true }, []);
    await act(async () => {});
    expect(request).not.toHaveBeenCalled();
  });

  it("shows the skeleton again while a new search loads", async () => {
    const { result, rerender } = renderCatalog(input, [
      firstPage(CATALOG_DEFAULT_VARS),
      { ...firstPage({ ...CATALOG_DEFAULT_VARS, search: "x" }), delay: Infinity },
    ]);
    await waitFor(() => expect(result.current.totalCount).toBe(1));
    expect(result.current.initialLoading).toBe(false);

    rerender({ ...input, searchQuery: "x" });
    await waitFor(() => expect(result.current.networkStatus).toBe(NetworkStatus.setVariables));
    expect(result.current.initialLoading).toBe(true);
  });
});
