// @vitest-environment happy-dom
import { InMemoryCache } from "@apollo/client";
import { MockedProvider } from "@apollo/client/testing/react";
import { screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";
import { AdminMastersClient } from "@/app/admin/masters/admin-masters-client";
import { AdminMastersDocument } from "@/generated/graphql";
import { LIST_PAGE_SIZE } from "@/lib/pagination/page-size";
import { renderWithIntl } from "@/test/render-with-intl";
import {
  type ApolloMockLeakSpyResult,
  installApolloMockLeakSpy,
} from "./utils/mock-apollo-paginated";

const mockPush = vi.fn();

vi.mock("next/navigation", () => ({
  redirect: vi.fn(),
  usePathname: () => "/admin/masters",
  useRouter: () => ({ push: mockPush, refresh: vi.fn(), replace: vi.fn() }),
  useSearchParams: () => new URLSearchParams(""),
}));

vi.mock("next/link", () => ({
  default: ({
    href,
    children,
    ...rest
  }: {
    href: string;
    children: React.ReactNode;
    [key: string]: unknown;
  }) => (
    <a href={href} {...rest}>
      {children}
    </a>
  ),
}));

vi.mock("next/image", () => ({
  default: ({
    src,
    alt,
    width,
    height,
    ...rest
  }: {
    src: string;
    alt: string;
    width: number;
    height: number;
    [key: string]: unknown;
  }) => (
    // biome-ignore lint/performance/noImgElement: deliberate next/image stub for tests
    <img src={src} alt={alt} width={width} height={height} {...rest} />
  ),
}));

vi.mock("sonner", () => ({ toast: { success: vi.fn(), error: vi.fn() } }));

type MasterNode = {
  __typename: "MasterCardgroup";
  id: string;
  name: string;
  description: string | null;
  status: "DRAFT" | "PUBLISHED";
  isDefaultStarter: boolean;
  sortOrder: number;
  cardCount: number;
};

type MasterEdge = {
  __typename: "MasterCatalogEdge";
  cursor: string;
  node: MasterNode;
};

type MasterConnection = {
  __typename: "MasterCatalogConnection";
  edges: MasterEdge[];
  pageInfo: {
    __typename: "PageInfo";
    hasNextPage: boolean;
    endCursor: string | null;
  };
  totalCount: number;
};

function makeMaster(i: number): MasterNode {
  return {
    __typename: "MasterCardgroup",
    id: `m-${i}`,
    name: `Deck m-${i}`,
    description: null,
    status: "DRAFT",
    isDefaultStarter: false,
    sortOrder: i,
    cardCount: 5,
  };
}

function makeEdge(master: MasterNode): MasterEdge {
  return {
    __typename: "MasterCatalogEdge",
    cursor: master.id,
    node: master,
  };
}

function makeConnection(masters: MasterNode[], hasNextPage: boolean): MasterConnection {
  return {
    __typename: "MasterCatalogConnection",
    edges: masters.map(makeEdge),
    pageInfo: {
      __typename: "PageInfo",
      hasNextPage,
      endCursor: masters[masters.length - 1]?.id ?? null,
    },
    totalCount: masters.length,
  };
}

function makeNextPage(masters: MasterNode[]) {
  const { totalCount: _, ...page } = makeConnection(masters, false);
  return page;
}

const BASE_VARS = {
  first: LIST_PAGE_SIZE,
};

let ioCallbacks: IntersectionObserverCallback[] = [];

class FakeIntersectionObserver {
  callback: IntersectionObserverCallback;
  constructor(cb: IntersectionObserverCallback) {
    this.callback = cb;
    ioCallbacks.push(cb);
  }
  observe() {}
  unobserve() {}
  disconnect() {
    ioCallbacks = ioCallbacks.filter((cb) => cb !== this.callback);
  }
  takeRecords(): IntersectionObserverEntry[] {
    return [];
  }
}

function fireIntersect() {
  const cb = ioCallbacks[ioCallbacks.length - 1];
  if (!cb) return;
  cb([{ isIntersecting: true } as IntersectionObserverEntry], {} as IntersectionObserver);
}

let leak: ApolloMockLeakSpyResult;

beforeEach(() => {
  ioCallbacks = [];
  mockPush.mockReset();
  vi.stubGlobal("IntersectionObserver", FakeIntersectionObserver);
  vi.spyOn(console, "error").mockImplementation(() => {});
  leak = installApolloMockLeakSpy({ operationNames: ["AdminMasters"] });
});

afterEach(() => {
  leak.assertNoLeaks();
  leak.teardown();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
  vi.useRealTimers();
});

describe("AdminMastersClient (broad page test)", () => {
  test("renders the master rows and the list container after the initial query", async () => {
    const masters = Array.from({ length: 3 }, (_, i) => makeMaster(i + 1));
    const connection = makeConnection(masters, false);

    const mocks = [
      {
        request: {
          query: AdminMastersDocument,
          variables: { ...BASE_VARS, search: null },
        },
        result: { data: { adminMasters: connection } },
      },
    ];

    const cache = new InMemoryCache();
    cache.writeQuery({
      query: AdminMastersDocument,
      variables: { ...BASE_VARS, search: null },
      data: { adminMasters: connection },
    });

    renderWithIntl(
      <MockedProvider mocks={mocks as never} cache={cache}>
        <AdminMastersClient />
      </MockedProvider>,
    );

    expect(await screen.findByText("Deck m-1")).toBeInTheDocument();
    expect(screen.getByText("Deck m-2")).toBeInTheDocument();
    expect(screen.getByText("Deck m-3")).toBeInTheDocument();

    expect(screen.getByTestId("admin-masters-list")).toBeInTheDocument();

    expect(screen.getByText("3 total")).toBeInTheDocument();

    expect(screen.getByRole("link", { name: /edit deck m-1/i })).toHaveAttribute(
      "href",
      expect.stringMatching(/^\/admin\/masters\/.+\/edit$/),
    );
  });

  test('search input debounces 300ms then refetches AdminMasters with search "ali"', async () => {
    const user = userEvent.setup({ delay: null });
    vi.useFakeTimers({ shouldAdvanceTime: true });

    const initialMasters = Array.from({ length: 2 }, (_, i) => makeMaster(i + 1));
    const searchMaster: MasterNode = { ...makeMaster(99), id: "m-ali", name: "Alpha Deck" };

    let searchQueryCalls = 0;
    const searchResult = vi.fn(() => {
      searchQueryCalls += 1;
      return { data: { adminMasters: makeConnection([searchMaster], false) } };
    });

    const mocks = [
      {
        request: {
          query: AdminMastersDocument,
          variables: { ...BASE_VARS, search: null },
        },
        result: { data: { adminMasters: makeConnection(initialMasters, false) } },
      },
      {
        request: {
          query: AdminMastersDocument,
          variables: { ...BASE_VARS, search: "ali" },
        },
        result: searchResult,
      },
    ];

    const cache = new InMemoryCache();
    cache.writeQuery({
      query: AdminMastersDocument,
      variables: { ...BASE_VARS, search: null },
      data: { adminMasters: makeConnection(initialMasters, false) },
    });

    renderWithIntl(
      <MockedProvider mocks={mocks as never} cache={cache}>
        <AdminMastersClient />
      </MockedProvider>,
    );

    expect(await screen.findByText("Deck m-1")).toBeInTheDocument();

    const searchInput = screen.getByRole("searchbox", { name: /search masters/i });

    await user.type(searchInput, "ali");

    vi.advanceTimersByTime(300);

    vi.useRealTimers();

    await waitFor(() => {
      expect(screen.getByText("Alpha Deck")).toBeInTheDocument();
    });

    expect(searchQueryCalls).toBe(1);
  });

  test("IntersectionObserver triggers fetchMore and appends the next page", async () => {
    const firstBatch = Array.from({ length: 20 }, (_, i) => makeMaster(i + 1));
    const secondBatch = Array.from({ length: 20 }, (_, i) => makeMaster(i + 21));
    const endCursor = `m-${firstBatch.length}`;

    let nextPageCalls = 0;
    const nextPageResult = vi.fn(() => {
      nextPageCalls += 1;
      return { data: { adminMasters: makeNextPage(secondBatch) } };
    });

    const mocks = [
      {
        request: {
          query: AdminMastersDocument,
          variables: { ...BASE_VARS, search: null },
        },
        result: { data: { adminMasters: makeConnection(firstBatch, true) } },
      },
      {
        request: {
          query: AdminMastersDocument,
          variables: { ...BASE_VARS, after: endCursor, search: null, withTotalCount: false },
        },
        delay: 50,
        result: nextPageResult,
      },
    ];

    const cache = new InMemoryCache();
    cache.writeQuery({
      query: AdminMastersDocument,
      variables: { ...BASE_VARS, search: null },
      data: { adminMasters: makeConnection(firstBatch, true) },
    });

    renderWithIntl(
      <MockedProvider mocks={mocks as never} cache={cache}>
        <AdminMastersClient />
      </MockedProvider>,
    );

    expect(await screen.findByText("Deck m-1")).toBeInTheDocument();

    fireIntersect();
    fireIntersect();

    await waitFor(() => {
      expect(screen.getByText("Deck m-21")).toBeInTheDocument();
    });

    expect(screen.getByText("Deck m-1")).toBeInTheDocument();
    expect(nextPageCalls).toBe(1);
  });

  test("fetchMore error shows the banner and Retry re-issues the request", async () => {
    const user = userEvent.setup({ delay: null });
    const firstBatch = Array.from({ length: 20 }, (_, i) => makeMaster(i + 1));
    const secondBatch = Array.from({ length: 20 }, (_, i) => makeMaster(i + 21));
    const endCursor = `m-${firstBatch.length}`;

    let fetchMoreCallCount = 0;

    const failResult = vi.fn(() => {
      fetchMoreCallCount += 1;
      return {
        errors: [{ message: "Could not load more masters. Please try again." }],
      };
    });

    const successResult = vi.fn(() => {
      fetchMoreCallCount += 1;
      return { data: { adminMasters: makeNextPage(secondBatch) } };
    });

    const fetchMoreVars = { ...BASE_VARS, after: endCursor, search: null, withTotalCount: false };

    const mocks = [
      {
        request: {
          query: AdminMastersDocument,
          variables: { ...BASE_VARS, search: null },
        },
        result: { data: { adminMasters: makeConnection(firstBatch, true) } },
      },
      {
        request: { query: AdminMastersDocument, variables: fetchMoreVars },
        result: failResult,
      },
      {
        request: { query: AdminMastersDocument, variables: fetchMoreVars },
        result: successResult,
      },
    ];

    const cache = new InMemoryCache();
    cache.writeQuery({
      query: AdminMastersDocument,
      variables: { ...BASE_VARS, search: null },
      data: { adminMasters: makeConnection(firstBatch, true) },
    });

    renderWithIntl(
      <MockedProvider mocks={mocks as never} cache={cache}>
        <AdminMastersClient />
      </MockedProvider>,
    );

    expect(await screen.findByText("Deck m-1")).toBeInTheDocument();

    fireIntersect();

    const banner = await screen.findByTestId("admin-masters-fetch-more-error");
    expect(banner).toBeInTheDocument();
    expect(fetchMoreCallCount).toBe(1);

    fireIntersect();
    fireIntersect();
    await new Promise((resolve) => setTimeout(resolve, 0));
    expect(fetchMoreCallCount).toBe(1);

    await user.click(screen.getByRole("button", { name: /retry/i }));

    await waitFor(() => {
      expect(screen.getByText("Deck m-21")).toBeInTheDocument();
    });

    expect(screen.queryByTestId("admin-masters-fetch-more-error")).not.toBeInTheDocument();
    expect(fetchMoreCallCount).toBe(2);
  });

  test("renders empty-state copy when the connection has no edges", async () => {
    const connection = makeConnection([], false);

    const cache = new InMemoryCache();
    cache.writeQuery({
      query: AdminMastersDocument,
      variables: { ...BASE_VARS, search: null },
      data: { adminMasters: connection },
    });

    const mocks = [
      {
        request: {
          query: AdminMastersDocument,
          variables: { ...BASE_VARS, search: null },
        },
        result: { data: { adminMasters: connection } },
      },
    ];

    renderWithIntl(
      <MockedProvider mocks={mocks as never} cache={cache}>
        <AdminMastersClient />
      </MockedProvider>,
    );

    const empty = await screen.findByTestId("admin-masters-empty");
    expect(empty).toHaveTextContent("No masters found.");
    expect(screen.queryByTestId("admin-masters-list")).not.toBeInTheDocument();
  });

  test("renders empty-state copy when the initial network load returns no edges", async () => {
    const connection = makeConnection([], false);

    const mocks = [
      {
        request: {
          query: AdminMastersDocument,
          variables: { ...BASE_VARS, search: null },
        },
        result: { data: { adminMasters: connection } },
      },
    ];

    renderWithIntl(
      <MockedProvider mocks={mocks as never}>
        <AdminMastersClient />
      </MockedProvider>,
    );

    const empty = await screen.findByTestId("admin-masters-empty");
    expect(empty).toHaveTextContent("No masters found.");
    expect(screen.queryByTestId("admin-masters-list")).not.toBeInTheDocument();
  });
});
