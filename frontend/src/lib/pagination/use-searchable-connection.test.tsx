// @vitest-environment happy-dom
import { InMemoryCache, NetworkStatus } from "@apollo/client";
import { MockLink } from "@apollo/client/testing";
import { MockedProvider } from "@apollo/client/testing/react";
import { act, renderHook, waitFor } from "@testing-library/react";
import { GraphQLError } from "graphql";
import type { ReactNode } from "react";
import { describe, expect, it, vi } from "vitest";
import {
  CardsByCardgroupConnectionDocument,
  type CardsByCardgroupConnectionQuery,
  type CardsByCardgroupConnectionQueryVariables,
  MasterCatalogDocument,
  type MasterCatalogQuery,
  type MasterCatalogQueryVariables,
} from "@/generated/graphql";
import { IntlWrapper } from "@/test/render-with-intl";
import enMessages from "../../../messages/en.json";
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
const input: UseSearchableConnectionInput<MasterCatalogQuery["masterCatalog"]> = {
  searchQuery: null,
  fetchMoreErrorMessage: "Could not load more decks",
};
const searchVars = { ...config.defaultVars, search: "x" };
const nextVars = { ...searchVars, after: "cursor-1", withTotalCount: false };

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
      <MockedProvider link={link}>
        <IntlWrapper>{children}</IntlWrapper>
      </MockedProvider>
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

  it("requests the next page without totalCount", async () => {
    const { result, request } = renderList(
      [
        page(searchVars),
        {
          request: { query: config.document, variables: nextVars },
          delay: 0,
          result: {
            data: {
              masterCatalog: {
                __typename: "MasterCatalogConnection",
                edges: [],
                pageInfo: EMPTY_PAGE_INFO,
              },
            },
          },
        },
      ],
      { ...input, searchQuery: "x" },
    );
    await waitFor(() => expect(result.current.totalCount).toBe(1));
    act(() => result.current.retryFetchMore());
    await waitFor(() => expect(result.current.pageInfo.hasNextPage).toBe(false));
    expect(request).toHaveBeenCalledTimes(2);
    expect(request.mock.calls.at(-1)?.[0].variables).toEqual(nextVars);
    expect(result.current.totalCount).toBe(1);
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
          surfaceBackendFetchMoreError ? enMessages.Errors.internal : input.fetchMoreErrorMessage,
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

const CARDGROUP_ID = "cg-1";
const cardsConfig: ListConnectionConfig<
  CardsByCardgroupConnectionQuery,
  CardsByCardgroupConnectionQueryVariables,
  "cardsByCardgroupConnection"
> = {
  document: CardsByCardgroupConnectionDocument,
  connectionField: "cardsByCardgroupConnection",
  defaultVars: { cardgroupId: CARDGROUP_ID, first: 20, search: null },
  logScope: "[test]",
  surfaceBackendFetchMoreError: true,
  skeletonOnFirstLoadOnly: false,
};

type CardEdge = CardsByCardgroupConnectionQuery["cardsByCardgroupConnection"]["edges"][number];

const edge = (id: string): CardEdge => ({
  __typename: "CardEdge",
  cursor: id,
  node: {
    __typename: "Card",
    id,
    front: `front-${id}`,
    back: `back-${id}`,
    userCardState: {
      __typename: "UserCardState",
      due: "2026-01-01T00:00:00Z",
      state: 0,
    },
    cardgroupId: CARDGROUP_ID,
  },
});

const seedPageInfo = {
  __typename: "PageInfo" as const,
  hasNextPage: false,
  hasPreviousPage: false,
  startCursor: "c-1",
  endCursor: "c-1",
};

const serverPage = {
  __typename: "CardConnection" as const,
  edges: [edge("c-1")],
  pageInfo: seedPageInfo,
  totalCount: 1,
};

function renderCards({
  connection = serverPage,
  mode = "fill",
  searchQuery = null,
  cache = new InMemoryCache(),
}: {
  connection?: CardsByCardgroupConnectionQuery["cardsByCardgroupConnection"] | null;
  mode?: "fill" | "replace";
  searchQuery?: string | null;
  cache?: InMemoryCache;
} = {}) {
  const variables =
    searchQuery === null
      ? cardsConfig.defaultVars
      : { ...cardsConfig.defaultVars, search: searchQuery };
  const link = new MockLink([
    {
      request: { query: cardsConfig.document, variables },
      delay: searchQuery === null ? 0 : Infinity,
      result: { data: { cardsByCardgroupConnection: serverPage } },
    },
  ]);
  const request = vi.spyOn(link, "request");
  const hook = renderHook(
    () =>
      useSearchableConnection(cardsConfig, {
        fetchMoreErrorMessage: "Could not load more cards",
        searchQuery,
        seed: { connection, mode },
      }),
    {
      wrapper: ({ children }) => (
        <MockedProvider cache={cache} link={link}>
          <IntlWrapper>{children}</IntlWrapper>
        </MockedProvider>
      ),
    },
  );
  return { ...hook, request };
}

function cacheWithCards() {
  const cache = new InMemoryCache();
  cache.writeQuery({
    query: cardsConfig.document,
    variables: cardsConfig.defaultVars,
    data: {
      cardsByCardgroupConnection: {
        ...serverPage,
        edges: [edge("c-9")],
        pageInfo: { ...seedPageInfo, startCursor: "c-9", endCursor: "c-9" },
      },
    },
  });
  return cache;
}

describe("useSearchableConnection with a seed", () => {
  it("does not request the first page when a seed is given", () => {
    const { result, request } = renderCards();
    expect(request).not.toHaveBeenCalled();
    expect(result.current.queryError).toBeUndefined();
    expect(result.current.networkStatus).toBe(NetworkStatus.ready);
    expect(result.current.edges).toEqual(serverPage.edges);
  });

  it("requests the first page when the seed connection is null", async () => {
    const { result } = renderCards({ connection: null });
    expect(result.current.networkStatus).toBe(NetworkStatus.loading);
    await waitFor(() => expect(result.current.networkStatus).toBe(NetworkStatus.ready));
    expect(result.current.edges).toEqual(serverPage.edges);
  });

  it("seeds the unfiltered list even when mounted with a search query", () => {
    const cache = new InMemoryCache();
    const query = cardsConfig.document;
    const variables = cardsConfig.defaultVars;
    const search = "apple";
    const request = { query, variables: { ...variables, search } };
    const { result } = renderCards({ cache, searchQuery: search });
    expect(cache.readQuery({ query, variables })).toEqual({
      cardsByCardgroupConnection: serverPage,
    });
    expect(cache.readQuery(request)).toBeNull();
    expect(result.current.edges).toEqual(serverPage.edges);
  });

  it("renders seeded edges before the query resolves and exposes queryVariables", () => {
    const { result } = renderCards();
    expect(result.current.edges).toHaveLength(1);
    expect(result.current.queryVariables).toEqual(cardsConfig.defaultVars);
  });

  it("treats a null seed connection as an empty page", () => {
    const { result } = renderCards({ connection: null });
    expect(result.current.edges).toEqual([]);
    expect(result.current.totalCount).toBe(0);
    expect(result.current.pageInfo.hasNextPage).toBe(false);
  });

  it("reads edges out of the config's connection field once the query resolves", async () => {
    const { result } = renderCards({ connection: null });
    await waitFor(() => {
      expect(result.current.edges).toHaveLength(1);
      expect(result.current.totalCount).toBe(1);
    });
    expect(result.current.edges[0]?.node.id).toBe("c-1");
  });

  it("keeps queryVariables.search in sync with a non-null search query", async () => {
    const { result } = renderCards({ searchQuery: "apple" });
    await waitFor(() => {
      expect(result.current.queryVariables.search).toBe("apple");
      expect(result.current.queryVariables.cardgroupId).toBe(CARDGROUP_ID);
    });
  });

  it("fill mode keeps the cached list over the seed", () => {
    const { result } = renderCards({ cache: cacheWithCards(), mode: "fill" });
    expect(result.current.edges).toEqual([edge("c-9")]);
  });

  it("replace mode overwrites the cached list with the seed", () => {
    const { result } = renderCards({ cache: cacheWithCards(), mode: "replace" });
    expect(result.current.edges).toEqual([edge("c-1")]);
  });
});
