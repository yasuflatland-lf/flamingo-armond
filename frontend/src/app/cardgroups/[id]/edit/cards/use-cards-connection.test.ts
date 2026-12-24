// @vitest-environment happy-dom
import { InMemoryCache, NetworkStatus } from "@apollo/client";
import { MockedProvider } from "@apollo/client/testing/react";
import { act, render, waitFor } from "@testing-library/react";
import { createElement, type ReactNode, useEffect } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import {
  CardsByCardgroupConnectionDocument,
  type CardsByCardgroupConnectionQuery,
} from "@/generated/graphql";
import { IntlWrapper } from "@/test/render-with-intl";
import {
  type ApolloMockLeakSpyResult,
  installApolloMockLeakSpy,
} from "../../../../../../__tests__/utils/mock-apollo-paginated";
import { type UseCardsConnectionResult, useCardsConnection } from "./use-cards-connection";

const CG_ID = "cg-1";
const PAGE_SIZE = 20;

const userCardState = (due: string, state: number) => ({
  __typename: "UserCardState" as const,
  due,
  state,
});

const CARD_1 = {
  __typename: "Card" as const,
  id: "c-1",
  front: "Hello",
  back: "Hola",
  userCardState: userCardState("2024-06-15", 0),
  cardgroupId: CG_ID,
};

const CARD_2 = {
  __typename: "Card" as const,
  id: "c-2",
  front: "Bye",
  back: "Adios",
  userCardState: userCardState("2024-06-15", 0),
  cardgroupId: CG_ID,
};

const CARD_3 = {
  __typename: "Card" as const,
  id: "c-3",
  front: "Three",
  back: "Tres",
  userCardState: userCardState("2024-06-15", 0),
  cardgroupId: CG_ID,
};

type CardLike = typeof CARD_1;

type CardConnectionData = CardsByCardgroupConnectionQuery["cardsByCardgroupConnection"];

function edge(card: CardLike) {
  return {
    __typename: "CardEdge" as const,
    cursor: card.id,
    node: card,
  };
}

function connection(cards: ReadonlyArray<CardLike>, hasNext = false): CardConnectionData {
  return {
    __typename: "CardConnection" as const,
    edges: cards.map(edge),
    pageInfo: {
      __typename: "PageInfo" as const,
      hasNextPage: hasNext,
      hasPreviousPage: false,
      startCursor: cards[0]?.id ?? null,
      endCursor: cards[cards.length - 1]?.id ?? null,
    },
    totalCount: cards.length,
  };
}

const DEFAULT_VARS = { cardgroupId: CG_ID, first: PAGE_SIZE, search: null };

type FakeObserver = {
  cb: IntersectionObserverCallback;
  observed: Element[];
  disconnected: boolean;
};

let observers: FakeObserver[] = [];

class FakeIntersectionObserver {
  private state: FakeObserver;
  constructor(cb: IntersectionObserverCallback) {
    this.state = { cb, observed: [], disconnected: false };
    observers.push(this.state);
  }
  observe(node: Element) {
    this.state.observed.push(node);
  }
  unobserve() {}
  disconnect() {
    this.state.disconnected = true;
  }
  takeRecords() {
    return [];
  }
}

function latestObserver(): FakeObserver | undefined {
  for (let i = observers.length - 1; i >= 0; i -= 1) {
    const o = observers[i];
    if (o && !o.disconnected) return o;
  }
  return undefined;
}

function fireIntersect() {
  const obs = latestObserver();
  if (!obs) return;
  obs.cb([{ isIntersecting: true } as IntersectionObserverEntry], {} as IntersectionObserver);
}

let leakSpy: ApolloMockLeakSpyResult;

beforeEach(() => {
  leakSpy = installApolloMockLeakSpy({ operationNames: ["CardsByCardgroupConnection"] });
  observers = [];
  vi.stubGlobal("IntersectionObserver", FakeIntersectionObserver);
});

afterEach(() => {
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
  vi.useRealTimers();
  leakSpy.assertNoLeaks();
  leakSpy.teardown();
});

// With renderHook alone, the observer has no sentinel node to watch.

type HookProps = {
  cardgroupId: string;
  searchQuery: string | null;
  initialConnection: ReturnType<typeof connection> | null;
  fetchMoreErrorMessage: string;
};

const FETCH_MORE_MSG = "Could not load more cards. Please try again.";

type HarnessOptions = {
  mocks: ReadonlyArray<unknown>;
  cache?: InMemoryCache;
  seedCards?: ReadonlyArray<CardLike> | null;
  seedHasNext?: boolean;
  initialSearchQuery?: string | null;
};

type HookHolder = {
  current: UseCardsConnectionResult | null;
};

function HookProbe({ props, holder }: { props: HookProps; holder: HookHolder }) {
  const value = useCardsConnection(props);
  holder.current = value;
  useEffect(() => {}, []);
  return createElement("div", {
    ref: value.sentinelRef,
    "data-testid": "use-cards-connection-sentinel",
  });
}

function renderUseCardsConnection(opts: HarnessOptions) {
  const seedCards = opts.seedCards ?? [CARD_1, CARD_2];
  const seed = opts.seedCards === null ? null : connection(seedCards, opts.seedHasNext ?? false);

  const cache = opts.cache ?? new InMemoryCache();
  if (!opts.cache && seed) {
    cache.writeQuery({
      query: CardsByCardgroupConnectionDocument,
      variables: DEFAULT_VARS,
      data: { cardsByCardgroupConnection: seed },
    });
  }

  const holder: HookHolder = { current: null };

  const initialProps: HookProps = {
    cardgroupId: CG_ID,
    searchQuery: opts.initialSearchQuery ?? null,
    initialConnection: seed,
    fetchMoreErrorMessage: FETCH_MORE_MSG,
  };

  const wrap = (props: HookProps): ReactNode =>
    createElement(
      MockedProvider,
      { mocks: opts.mocks as never, cache } as never,
      createElement(HookProbe, { props, holder }),
    );

  const utils = render(wrap(initialProps), { wrapper: IntlWrapper });

  const result = {
    get current(): UseCardsConnectionResult {
      if (!holder.current) {
        throw new Error("useCardsConnection has not produced a value yet");
      }
      return holder.current;
    },
  };

  const rerender = (next: HookProps) => {
    utils.rerender(wrap(next));
  };

  return { result, rerender };
}

describe("useCardsConnection", () => {
  it("fetchingMore reflects NetworkStatus.fetchMore mid-fetch and clears after", async () => {
    const page1 = connection([CARD_1, CARD_2], true);
    const cache = new InMemoryCache();
    cache.writeQuery({
      query: CardsByCardgroupConnectionDocument,
      variables: DEFAULT_VARS,
      data: { cardsByCardgroupConnection: page1 },
    });

    const initialMock = {
      request: { query: CardsByCardgroupConnectionDocument, variables: DEFAULT_VARS },
      result: { data: { cardsByCardgroupConnection: page1 } },
    };
    // The delay keeps the in-flight state observable.
    const { totalCount: _, ...page2 } = connection([CARD_3]);
    const page2Mock = {
      request: {
        query: CardsByCardgroupConnectionDocument,
        variables: { ...DEFAULT_VARS, after: CARD_2.id, withTotalCount: false },
      },
      delay: 200,
      result: { data: { cardsByCardgroupConnection: page2 } },
    };

    const { result } = renderUseCardsConnection({
      mocks: [initialMock, page2Mock],
      cache,
      seedCards: [CARD_1, CARD_2],
      seedHasNext: true,
    });

    expect(result.current.fetchingMore).toBe(false);
    expect(result.current.networkStatus).toBe(NetworkStatus.ready);

    act(() => {
      fireIntersect();
    });

    await waitFor(() => {
      expect(result.current.networkStatus).toBe(NetworkStatus.fetchMore);
    });
    expect(result.current.fetchingMore).toBe(true);

    await waitFor(() => {
      expect(result.current.edges).toHaveLength(3);
    });
    await waitFor(() => {
      expect(result.current.fetchingMore).toBe(false);
    });
    expect(result.current.networkStatus).toBe(NetworkStatus.ready);
  });

  it("sets fetchingMore=true during cache-and-network re-fetch when edges are already present", async () => {
    const page1 = connection([CARD_1, CARD_2], false);
    const cache = new InMemoryCache();
    cache.writeQuery({
      query: CardsByCardgroupConnectionDocument,
      variables: DEFAULT_VARS,
      data: { cardsByCardgroupConnection: page1 },
    });

    // The delay keeps the in-flight state observable.
    const searchMock = {
      request: {
        query: CardsByCardgroupConnectionDocument,
        variables: { ...DEFAULT_VARS, search: "hello" },
      },
      delay: 300,
      result: { data: { cardsByCardgroupConnection: connection([CARD_3]) } },
    };

    const { result, rerender } = renderUseCardsConnection({
      mocks: [searchMock],
      cache,
      seedCards: [CARD_1, CARD_2],
      seedHasNext: false,
      initialSearchQuery: null,
    });

    expect(result.current.edges).toHaveLength(2);
    expect(result.current.fetchingMore).toBe(false);

    rerender({
      cardgroupId: CG_ID,
      searchQuery: "hello",
      initialConnection: page1,
      fetchMoreErrorMessage: FETCH_MORE_MSG,
    });

    await waitFor(() => {
      expect(result.current.loading).toBe(true);
    });
    expect(result.current.networkStatus).toBe(NetworkStatus.setVariables);
    expect(result.current.edges.length).toBeGreaterThan(0);
    expect(result.current.fetchingMore).toBe(true);

    await waitFor(() => {
      expect(result.current.loading).toBe(false);
    });
    expect(result.current.fetchingMore).toBe(false);
  });

  it("fetchingMore stays false during initial load when no edges are cached yet", async () => {
    const coldCache = new InMemoryCache();

    const initialLoadMock = {
      request: { query: CardsByCardgroupConnectionDocument, variables: DEFAULT_VARS },
      delay: 300,
      result: { data: { cardsByCardgroupConnection: connection([CARD_1]) } },
    };

    const { result } = renderUseCardsConnection({
      mocks: [initialLoadMock],
      cache: coldCache,
      seedCards: null,
    });

    await waitFor(() => {
      expect(result.current.loading).toBe(true);
    });
    expect(result.current.networkStatus).toBe(NetworkStatus.loading);
    expect(result.current.edges).toHaveLength(0);
    expect(result.current.fetchingMore).toBe(false);

    await waitFor(() => {
      expect(result.current.loading).toBe(false);
    });
    expect(result.current.fetchingMore).toBe(false);
  });

  it("queryError is non-null when the initial query fails with a network error", async () => {
    const cache = new InMemoryCache();

    const failingMock = {
      request: { query: CardsByCardgroupConnectionDocument, variables: DEFAULT_VARS },
      error: new Error("network failure"),
    };

    const { result } = renderUseCardsConnection({
      mocks: [failingMock],
      cache,
      seedCards: null,
    });

    await waitFor(() => {
      expect(result.current.queryError).toBeDefined();
    });

    expect(result.current.queryError?.message).toBeDefined();
  });
});
