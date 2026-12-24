// @vitest-environment happy-dom
import { InMemoryCache, NetworkStatus } from "@apollo/client";
import { MockedProvider } from "@apollo/client/testing/react";
import { screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { GraphQLError } from "graphql";
import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";
import { AdminUsersClient } from "@/app/admin/users/admin-users-client";
import { AdminRolesDocument, AdminUsersDocument } from "@/generated/graphql";
import { LIST_PAGE_SIZE } from "@/lib/pagination/page-size";
import { renderWithIntl } from "@/test/render-with-intl";

const mockPush = vi.fn();

vi.mock("next/navigation", () => ({
  redirect: vi.fn(),
  usePathname: () => "/admin/users",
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

type UserNode = {
  __typename: "User";
  id: string;
  displayName: string;
  bio: null;
  avatarUrl: null;
  lastSignInAt: null;
};

type UserEdge = {
  __typename: "UserEdge";
  cursor: string;
  node: UserNode;
};

const ADMIN_ROLES_MOCK = {
  request: { query: AdminRolesDocument, variables: {} },
  result: {
    data: {
      roles: [{ __typename: "Role" as const, id: "role-general", name: "general" }],
    },
  },
};

function makeUser(i: number): UserNode {
  return {
    __typename: "User",
    id: `user-${i}`,
    displayName: `User ${i}`,
    bio: null,
    avatarUrl: null,
    lastSignInAt: null,
  };
}

function makeEdge(user: UserNode): UserEdge {
  return {
    __typename: "UserEdge",
    cursor: user.id,
    node: user,
  };
}

function makeConnection(
  users: UserNode[],
  hasNextPage: boolean,
): {
  __typename: "UserConnection";
  edges: UserEdge[];
  pageInfo: {
    __typename: "PageInfo";
    hasNextPage: boolean;
    endCursor: string | null;
  };
  totalCount: number;
} {
  return {
    __typename: "UserConnection",
    edges: users.map(makeEdge),
    pageInfo: {
      __typename: "PageInfo",
      hasNextPage,
      endCursor: users[users.length - 1]?.id ?? null,
    },
    totalCount: users.length,
  };
}

function makeNextPage(users: UserNode[]) {
  const { totalCount: _, ...page } = makeConnection(users, false);
  return page;
}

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

beforeEach(() => {
  ioCallbacks = [];
  mockPush.mockReset();
  vi.stubGlobal("IntersectionObserver", FakeIntersectionObserver);
  vi.spyOn(console, "warn").mockImplementation(() => {});
  vi.spyOn(console, "error").mockImplementation(() => {});
});

afterEach(() => {
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
  vi.useRealTimers();
});

describe("AdminUsersClient", () => {
  test("renders edges with display name and edit affordances and shows totalCount", async () => {
    const users = Array.from({ length: 3 }, (_, i) => makeUser(i + 1));
    const connection = makeConnection(users, false);

    const mocks = [
      ADMIN_ROLES_MOCK,
      {
        request: {
          query: AdminUsersDocument,
          variables: { first: LIST_PAGE_SIZE, search: null },
        },
        result: { data: { users: connection } },
      },
    ];

    const cache = new InMemoryCache();
    cache.writeQuery({
      query: AdminUsersDocument,
      variables: { first: LIST_PAGE_SIZE, search: null },
      data: { users: connection },
    });

    renderWithIntl(
      <MockedProvider mocks={mocks as never} cache={cache}>
        <AdminUsersClient />
      </MockedProvider>,
    );

    expect(await screen.findByText("User 1")).toBeInTheDocument();
    expect(screen.getByText("User 2")).toBeInTheDocument();
    expect(screen.getByText("User 3")).toBeInTheDocument();

    expect(screen.queryByRole("checkbox", { name: "general" })).not.toBeInTheDocument();
    expect(screen.getAllByRole("button", { name: /edit user/i })).toHaveLength(3);

    expect(screen.getByText("3 total")).toBeInTheDocument();
  });

  test('debounced search issues AdminUsersDocument exactly once with search "ali" after 300ms', async () => {
    const user = userEvent.setup({ delay: null });
    vi.useFakeTimers({ shouldAdvanceTime: true });

    const initialUsers = Array.from({ length: 2 }, (_, i) => makeUser(i + 1));
    const searchUsers = [
      {
        __typename: "User" as const,
        id: "user-ali",
        displayName: "Alice",
        bio: null,
        avatarUrl: null,
        lastSignInAt: null,
      },
    ];

    let searchQueryCalls = 0;
    const searchResult = vi.fn(() => {
      searchQueryCalls += 1;
      return { data: { users: makeConnection(searchUsers, false) } };
    });

    const mocks = [
      ADMIN_ROLES_MOCK,
      {
        request: {
          query: AdminUsersDocument,
          variables: { first: LIST_PAGE_SIZE, search: null },
        },
        result: { data: { users: makeConnection(initialUsers, false) } },
      },
      {
        request: {
          query: AdminUsersDocument,
          variables: { first: LIST_PAGE_SIZE, search: "ali" },
        },
        result: searchResult,
      },
    ];

    const cache = new InMemoryCache();
    cache.writeQuery({
      query: AdminUsersDocument,
      variables: { first: LIST_PAGE_SIZE, search: null },
      data: { users: makeConnection(initialUsers, false) },
    });

    renderWithIntl(
      <MockedProvider mocks={mocks as never} cache={cache}>
        <AdminUsersClient />
      </MockedProvider>,
    );

    expect(await screen.findByText("User 1")).toBeInTheDocument();

    const searchInput = screen.getByRole("searchbox", { name: /search users/i });

    await user.type(searchInput, "ali");

    vi.advanceTimersByTime(300);

    vi.useRealTimers();

    await waitFor(() => {
      expect(screen.getByText("Alice")).toBeInTheDocument();
    });

    expect(searchQueryCalls).toBe(1);
  });

  test("fetchMoreError stops the IO loop and Retry re-issues the request", async () => {
    const user = userEvent.setup({ delay: null });
    const firstBatch = Array.from({ length: 20 }, (_, i) => makeUser(i + 1));
    const secondBatch = Array.from({ length: 20 }, (_, i) => makeUser(i + 21));
    const endCursor = `user-${firstBatch.length}`;

    let fetchMoreCallCount = 0;

    const failResult = vi.fn(() => {
      fetchMoreCallCount += 1;
      return {
        errors: [{ message: "Could not load more users. Please try again." }],
      };
    });

    const successResult = vi.fn(() => {
      fetchMoreCallCount += 1;
      return { data: { users: makeNextPage(secondBatch) } };
    });

    const fetchMoreVars = {
      first: LIST_PAGE_SIZE,
      after: endCursor,
      withTotalCount: false,
      search: null,
    };

    const mocks = [
      ADMIN_ROLES_MOCK,
      {
        request: {
          query: AdminUsersDocument,
          variables: { first: LIST_PAGE_SIZE, search: null },
        },
        result: { data: { users: makeConnection(firstBatch, true) } },
      },
      {
        request: {
          query: AdminUsersDocument,
          variables: fetchMoreVars,
        },
        result: failResult,
      },
      {
        request: {
          query: AdminUsersDocument,
          variables: fetchMoreVars,
        },
        result: successResult,
      },
    ];

    const cache = new InMemoryCache();
    cache.writeQuery({
      query: AdminUsersDocument,
      variables: { first: LIST_PAGE_SIZE, search: null },
      data: { users: makeConnection(firstBatch, true) },
    });

    renderWithIntl(
      <MockedProvider mocks={mocks as never} cache={cache}>
        <AdminUsersClient />
      </MockedProvider>,
    );

    expect(await screen.findByText("User 1")).toBeInTheDocument();

    fireIntersect();

    const banner = await screen.findByTestId("admin-users-fetch-more-error");
    expect(banner).toBeInTheDocument();
    expect(fetchMoreCallCount).toBe(1);

    fireIntersect();
    fireIntersect();
    await new Promise((resolve) => setTimeout(resolve, 0));
    expect(fetchMoreCallCount).toBe(1);

    await user.click(screen.getByRole("button", { name: /retry/i }));

    await waitFor(() => {
      expect(screen.getByText("User 21")).toBeInTheDocument();
    });

    expect(screen.queryByTestId("admin-users-fetch-more-error")).not.toBeInTheDocument();
    expect(fetchMoreCallCount).toBe(2);
  });

  test("shows loading-more indicator while fetchMore is in flight using named NetworkStatus.fetchMore", async () => {
    const firstBatch = Array.from({ length: 20 }, (_, i) => makeUser(i + 1));
    const secondBatch = Array.from({ length: 20 }, (_, i) => makeUser(i + 21));
    const endCursor = `user-${firstBatch.length}`;

    expect(NetworkStatus.fetchMore).toBe(3);

    const mocks = [
      ADMIN_ROLES_MOCK,
      {
        request: {
          query: AdminUsersDocument,
          variables: { first: LIST_PAGE_SIZE, search: null },
        },
        result: { data: { users: makeConnection(firstBatch, true) } },
      },
      // Keep the request pending long enough to check the loading indicator.
      {
        request: {
          query: AdminUsersDocument,
          variables: {
            first: LIST_PAGE_SIZE,
            after: endCursor,
            withTotalCount: false,
            search: null,
          },
        },
        delay: 200,
        result: { data: { users: makeNextPage(secondBatch) } },
      },
    ];

    const cache = new InMemoryCache();
    cache.writeQuery({
      query: AdminUsersDocument,
      variables: { first: LIST_PAGE_SIZE, search: null },
      data: { users: makeConnection(firstBatch, true) },
    });

    renderWithIntl(
      <MockedProvider mocks={mocks as never} cache={cache}>
        <AdminUsersClient />
      </MockedProvider>,
    );

    expect(await screen.findByText("User 1")).toBeInTheDocument();

    fireIntersect();

    const indicator = await screen.findByTestId("admin-users-loading-more");
    expect(indicator).toBeInTheDocument();

    await waitFor(
      () => {
        expect(screen.queryByTestId("admin-users-loading-more")).not.toBeInTheDocument();
      },
      { timeout: 1000 },
    );

    expect(screen.getByText("User 21")).toBeInTheDocument();
  });

  test("renders permission-denied banner without Retry when AdminUsers returns FORBIDDEN", async () => {
    const mocks = [
      ADMIN_ROLES_MOCK,
      {
        request: {
          query: AdminUsersDocument,
          variables: { first: LIST_PAGE_SIZE, search: null },
        },
        result: {
          errors: [
            new GraphQLError("admin role required", {
              extensions: { code: "FORBIDDEN" },
            }),
          ],
        },
      },
    ];

    renderWithIntl(
      <MockedProvider mocks={mocks as never}>
        <AdminUsersClient />
      </MockedProvider>,
    );

    const banner = await screen.findByTestId("admin-users-query-error");
    expect(banner).toBeInTheDocument();
    expect(banner).toHaveTextContent("You do not have permission to view this page.");

    // Retrying the same request would fail again.
    expect(screen.queryByRole("button", { name: /retry/i })).not.toBeInTheDocument();
  });

  test("renders empty-state copy when the connection has no edges", async () => {
    const connection = makeConnection([], false);
    const cache = new InMemoryCache();
    cache.writeQuery({
      query: AdminUsersDocument,
      variables: { first: LIST_PAGE_SIZE, search: null },
      data: { users: connection },
    });
    const mocks = [
      {
        request: {
          query: AdminUsersDocument,
          variables: { first: LIST_PAGE_SIZE, search: null },
        },
        result: { data: { users: connection } },
      },
      ADMIN_ROLES_MOCK,
    ];

    renderWithIntl(
      <MockedProvider mocks={mocks as never} cache={cache}>
        <AdminUsersClient />
      </MockedProvider>,
    );

    const empty = await screen.findByTestId("admin-users-empty");
    expect(empty).toHaveTextContent("No users found.");
    expect(screen.queryByTestId("admin-users-list")).not.toBeInTheDocument();
  });
});
