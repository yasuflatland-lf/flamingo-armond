// @vitest-environment happy-dom
import { NetworkStatus } from "@apollo/client";
import { MockLink } from "@apollo/client/testing";
import { MockedProvider } from "@apollo/client/testing/react";
import { act, renderHook, waitFor } from "@testing-library/react";
import { GraphQLError } from "graphql";
import type { ReactNode } from "react";
import { describe, expect, it, vi } from "vitest";
import {
  MasterCatalogDocument,
  type MasterCatalogQuery,
  type MasterCatalogQueryVariables,
} from "@/generated/graphql";
import { EMPTY_PAGE_INFO } from "./empty-page-info";
import {
  type ListConnectionConfig,
  type UseSearchableConnectionInput,
  useSearchableConnection,
} from "./use-searchable-connection";

const config: ListConnectionConfig<
  MasterCatalogQuery,
  MasterCatalogQueryVariables,
  "masterCatalog"
> = {
  document: MasterCatalogDocument,
  connectionField: "masterCatalog",
  defaultVars: { first: 7, search: null },
  logScope: "[test]",
  surfaceBackendFetchMoreError: true,
  skeletonOnFirstLoadOnly: true,
};
const input: UseSearchableConnectionInput = {
  searchQuery: null,
  fetchMoreErrorMessage: "Could not load more decks",
};
const searchVars = { ...config.defaultVars, search: "x" };
const nextVars = { ...searchVars, after: "cursor-1" };

function page(variables: MasterCatalogQueryVariables): MockLink.MockedResponse {
  return {
    request: { query: config.document, variables },
    delay: 0,
    result: {
      data: {
        masterCatalog: {
          __typename: "MasterCatalogConnection",
          edges: [],
          totalCount: 1,
          pageInfo: { ...EMPTY_PAGE_INFO, hasNextPage: true, endCursor: "cursor-1" },
        },
      },
    },
  };
}

function renderList(mocks: MockLink.MockedResponse[], options = input, listConfig = config) {
  const link = new MockLink(mocks);
  const request = vi.spyOn(link, "request");
  const hook = renderHook((props) => useSearchableConnection(listConfig, props), {
    initialProps: options,
    wrapper: ({ children }: { children: ReactNode }) => (
      <MockedProvider link={link}>{children}</MockedProvider>
    ),
  });
  return { ...hook, request };
}

describe("useSearchableConnection", () => {
  it("uses the exact default variables for the unfiltered list", async () => {
    const { result } = renderList([page(config.defaultVars)]);
    await waitFor(() => expect(result.current.totalCount).toBe(1));
    expect(result.current.queryVariables).toBe(config.defaultVars);
  });

  it.each([true, false])(
    "requests the filtered next page and maps its error (surfaceBackendFetchMoreError=%s)",
    async (surfaceBackendFetchMoreError) => {
      const backendMessage = "Unable to load this page";
      const nextPage = vi.fn(() => ({
        errors: [new GraphQLError(backendMessage, { extensions: { code: "INTERNAL" } })],
      }));
      const { result } = renderList(
        [
          page(searchVars),
          { request: { query: config.document, variables: nextVars }, result: nextPage, delay: 0 },
        ],
        { ...input, searchQuery: "x" },
        { ...config, surfaceBackendFetchMoreError },
      );
      await waitFor(() => expect(result.current.pageInfo.hasNextPage).toBe(true));
      expect(result.current.queryVariables).toEqual(searchVars);
      act(() => result.current.retryFetchMore());
      await waitFor(() =>
        expect(result.current.fetchMoreError).toBe(
          surfaceBackendFetchMoreError ? backendMessage : input.fetchMoreErrorMessage,
        ),
      );
      expect(nextPage).toHaveBeenCalledOnce();
    },
  );

  it.each([true, false])(
    "preserves the search loading policy (skeletonOnFirstLoadOnly=%s)",
    async (skeletonOnFirstLoadOnly) => {
      const { result, rerender } = renderList(
        [page(config.defaultVars), { ...page(searchVars), delay: Infinity }],
        input,
        { ...config, skeletonOnFirstLoadOnly },
      );
      expect(result.current.initialLoading).toBe(true);
      await waitFor(() => expect(result.current.networkStatus).toBe(NetworkStatus.ready));
      rerender({ ...input, searchQuery: "x" });
      await waitFor(() => expect(result.current.networkStatus).toBe(NetworkStatus.setVariables));
      expect(result.current.initialLoading).toBe(!skeletonOnFirstLoadOnly);
    },
  );

  it("skips the query while inactive", async () => {
    const { request } = renderList([], { ...input, skip: true });
    await act(async () => {});
    expect(request).not.toHaveBeenCalled();
  });
});
