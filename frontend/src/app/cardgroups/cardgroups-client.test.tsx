// @vitest-environment happy-dom
import { InMemoryCache } from "@apollo/client";
import { MockedProvider } from "@apollo/client/testing/react";
import { act, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { GraphQLError } from "graphql";
import { toast } from "sonner";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { hasSeededMyCardgroups, prependMyCardgroupEdge } from "@/features/cardgroups/cache";
import { CARDGROUPS_DEFAULT_VARS } from "@/features/cardgroups/documents";
import {
  CreateCardgroupDocument,
  DeleteCardgroupDocument,
  MyCardgroupsConnectionDocument,
} from "@/generated/graphql";
import { LIST_PAGE_SIZE } from "@/lib/pagination/page-size";
import { UndoDeleteProvider, useUndoDelete } from "@/lib/undo-delete";
import { renderWithIntl } from "@/test/render-with-intl";
import {
  type ApolloMockLeakSpyResult,
  installApolloMockLeakSpy,
} from "../../../__tests__/utils/mock-apollo-paginated";
import enMessages from "../../../messages/en.json";
import jaMessages from "../../../messages/ja.json";
import CardgroupsClient from "./cardgroups-client";

let lastToastLabel: string | undefined;
let lastUndoAction: (() => void) | undefined;
vi.mock("sonner", () => ({
  toast: Object.assign(
    vi.fn((label: string, opts?: { action?: { onClick?: () => void } }) => {
      lastToastLabel = label;
      lastUndoAction = opts?.action?.onClick;
      return "toast-id";
    }),
    { dismiss: vi.fn(), error: vi.fn() },
  ),
  Toaster: () => null,
}));

vi.mock("next/navigation", () => ({
  useRouter: () => ({ push: vi.fn(), refresh: vi.fn() }),
  redirect: vi.fn((path: string) => {
    throw new Error(`REDIRECT:${path}`);
  }),
  usePathname: () => "/cardgroups",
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

const CG_1 = {
  __typename: "Cardgroup" as const,
  id: "cg-1",
  name: "Spanish Vocab",
  updatedAt: "2024-06-15T10:00:00.000Z",
};

const CG_2 = {
  __typename: "Cardgroup" as const,
  id: "cg-2",
  name: "Math Formulas",
  updatedAt: "2024-05-20T08:00:00.000Z",
};

const CG_3 = {
  __typename: "Cardgroup" as const,
  id: "cg-3",
  name: "Biology Notes",
  updatedAt: "2024-04-10T06:00:00.000Z",
};

function cgEdge(cg: typeof CG_1) {
  return {
    __typename: "CardgroupEdge" as const,
    cursor: cg.id,
    node: cg,
  };
}

function makeConnection(items: (typeof CG_1)[], hasNextPage = false, totalCount?: number) {
  return {
    __typename: "CardgroupConnection" as const,
    edges: items.map(cgEdge),
    pageInfo: {
      __typename: "PageInfo" as const,
      hasNextPage,
      hasPreviousPage: false,
      startCursor: items[0]?.id ?? null,
      endCursor: items[items.length - 1]?.id ?? null,
    },
    totalCount: totalCount ?? items.length,
  };
}

function makeNextPage(items: (typeof CG_1)[]) {
  const { totalCount: _, ...page } = makeConnection(items, false);
  return page;
}

let ioCallbacks: IntersectionObserverCallback[] = [];

class FakeIntersectionObserver {
  constructor(cb: IntersectionObserverCallback) {
    ioCallbacks.push(cb);
  }
  observe() {}
  unobserve() {}
  disconnect() {}
  takeRecords() {
    return [];
  }
}

function fireIntersect() {
  const cb = ioCallbacks[ioCallbacks.length - 1];
  if (!cb) return;
  cb([{ isIntersecting: true } as IntersectionObserverEntry], {} as IntersectionObserver);
}

let leakSpy: ApolloMockLeakSpyResult;

beforeEach(() => {
  leakSpy = installApolloMockLeakSpy({
    operationNames: ["MyCardgroupsConnection", "DeleteCardgroup", "CreateCardgroup"],
  });
  ioCallbacks = [];
  vi.mocked(toast.error).mockClear();
  lastToastLabel = undefined;
  lastUndoAction = undefined;
  vi.stubGlobal("IntersectionObserver", FakeIntersectionObserver);
});

afterEach(() => {
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
  vi.useRealTimers();
  leakSpy.assertNoLeaks();
  leakSpy.teardown();
});

function ScheduleDeleteButton() {
  const { scheduleDelete } = useUndoDelete();

  return (
    <button
      type="button"
      onClick={() => {
        scheduleDelete({
          id: CG_1.id,
          label: "Cardgroup deleted",
          retainAcrossNavigation: true,
          optimisticRollback: vi.fn(),
          commitDelete: vi.fn().mockResolvedValue(undefined),
        });
      }}
    >
      Schedule delete
    </button>
  );
}

function renderClient(
  mocks: unknown[],
  initialConnection: ReturnType<typeof makeConnection> | null = null,
  cache?: InMemoryCache,
  intl?: { locale: "en" | "ja"; messages: typeof enMessages },
) {
  return renderWithIntl(
    <MockedProvider mocks={mocks as never} cache={cache}>
      <UndoDeleteProvider>
        <CardgroupsClient initialConnection={initialConnection} />
      </UndoDeleteProvider>
    </MockedProvider>,
    intl,
  );
}

function withName(template: string, name: string) {
  return template.replace("{name}", name);
}

describe("<CardgroupsClient>", () => {
  it("a remount with a stale server page keeps a committed deletion", () => {
    const cache = new InMemoryCache();
    const initial = makeConnection([CG_1, CG_2]);
    const { unmount } = renderClient([], initial, cache);
    expect(screen.getByText(CG_1.name)).toBeInTheDocument();

    const query = { query: MyCardgroupsConnectionDocument, variables: CARDGROUPS_DEFAULT_VARS };
    act(() => {
      cache.writeQuery({ ...query, data: { myCardgroupsConnection: makeConnection([CG_2]) } });
    });
    unmount();

    renderClient([], initial, cache);
    expect(screen.getByText(CG_2.name)).toBeInTheDocument();
    expect(screen.queryByText(CG_1.name)).not.toBeInTheDocument();
    expect(cache.readQuery(query)?.myCardgroupsConnection.totalCount).toBe(1);
  });

  it("a remount with a stale server page keeps a deck created after the first visit", () => {
    const cache = new InMemoryCache();
    const initial = makeConnection([CG_1]);
    const { unmount } = renderClient([], initial, cache);
    unmount();
    prependMyCardgroupEdge(cache, CG_2);

    renderClient([], initial, cache);
    expect(screen.getByText(CG_1.name)).toBeInTheDocument();
    expect(screen.getByText(CG_2.name)).toBeInTheDocument();
  });

  it("the first mount replaces a list another screen wrote into a cold cache", () => {
    const cache = new InMemoryCache();
    prependMyCardgroupEdge(cache, CG_3);

    renderClient([], makeConnection([CG_1, CG_2, CG_3]), cache);
    expect(screen.getByText(CG_1.name)).toBeInTheDocument();
    expect(screen.getByText(CG_2.name)).toBeInTheDocument();
    expect(screen.getByText(CG_3.name)).toBeInTheDocument();
  });

  it("marks the cache as seeded on mount even without a server page", () => {
    const cache = new InMemoryCache();
    const mock = {
      request: { query: MyCardgroupsConnectionDocument, variables: CARDGROUPS_DEFAULT_VARS },
      result: { data: { myCardgroupsConnection: makeConnection([]) } },
    };

    renderClient([mock], null, cache);
    expect(hasSeededMyCardgroups(cache)).toBe(true);
  });

  it("hides the 'New cardgroup' header button below md", async () => {
    const cache = new InMemoryCache();
    const emptyConn = makeConnection([]);
    cache.writeQuery({
      query: MyCardgroupsConnectionDocument,
      variables: { first: LIST_PAGE_SIZE, search: null },
      data: { myCardgroupsConnection: emptyConn },
    });

    const initialMock = {
      request: {
        query: MyCardgroupsConnectionDocument,
        variables: { first: LIST_PAGE_SIZE, search: null },
      },
      result: { data: { myCardgroupsConnection: emptyConn } },
    };

    renderClient([initialMock], null, cache);

    const button = await screen.findByTestId("cardgroups-header-new-btn");
    expect(button.className).toContain("hidden");
    expect(button.className).toContain("md:inline-flex");
  });

  it("opens the create-cardgroup drawer when the desktop 'New cardgroup' button is clicked", async () => {
    const user = userEvent.setup();
    const cache = new InMemoryCache();
    const emptyConn = makeConnection([]);
    cache.writeQuery({
      query: MyCardgroupsConnectionDocument,
      variables: { first: LIST_PAGE_SIZE, search: null },
      data: { myCardgroupsConnection: emptyConn },
    });
    const initialMock = {
      request: {
        query: MyCardgroupsConnectionDocument,
        variables: { first: LIST_PAGE_SIZE, search: null },
      },
      result: { data: { myCardgroupsConnection: emptyConn } },
    };

    renderClient([initialMock], null, cache);

    await user.click(await screen.findByTestId("cardgroups-header-new-btn"));

    expect(await screen.findByRole("textbox", { name: /name/i })).toBeInTheDocument();
  });

  it("opens the create-cardgroup drawer on the flamingo:add-cardgroup event (nav-header +)", async () => {
    const cache = new InMemoryCache();
    const emptyConn = makeConnection([]);
    cache.writeQuery({
      query: MyCardgroupsConnectionDocument,
      variables: { first: LIST_PAGE_SIZE, search: null },
      data: { myCardgroupsConnection: emptyConn },
    });
    const initialMock = {
      request: {
        query: MyCardgroupsConnectionDocument,
        variables: { first: LIST_PAGE_SIZE, search: null },
      },
      result: { data: { myCardgroupsConnection: emptyConn } },
    };

    renderClient([initialMock], null, cache);
    await screen.findByTestId("cardgroups-header-new-btn");

    const event = new CustomEvent("flamingo:add-cardgroup", { cancelable: true });
    act(() => {
      window.dispatchEvent(event);
    });
    expect(event.defaultPrevented).toBe(true);
    expect(await screen.findByRole("textbox", { name: /name/i })).toBeInTheDocument();
  });

  it("renders empty state when no cardgroups and no search", async () => {
    const cache = new InMemoryCache();
    const emptyConn = makeConnection([]);
    cache.writeQuery({
      query: MyCardgroupsConnectionDocument,
      variables: { first: LIST_PAGE_SIZE, search: null },
      data: { myCardgroupsConnection: emptyConn },
    });

    const initialMock = {
      request: {
        query: MyCardgroupsConnectionDocument,
        variables: { first: LIST_PAGE_SIZE, search: null },
      },
      result: { data: { myCardgroupsConnection: emptyConn } },
    };

    renderClient([initialMock], null, cache);

    expect(await screen.findByTestId("cardgroups-empty")).toBeInTheDocument();
    expect(screen.getByText("No cardgroups yet")).toBeInTheDocument();
    expect(screen.queryByTestId("cardgroups-list")).not.toBeInTheDocument();
  });

  it("opens the create-cardgroup drawer when the empty-state CTA button is clicked", async () => {
    const user = userEvent.setup();
    const cache = new InMemoryCache();
    const emptyConn = makeConnection([]);
    cache.writeQuery({
      query: MyCardgroupsConnectionDocument,
      variables: { first: LIST_PAGE_SIZE, search: null },
      data: { myCardgroupsConnection: emptyConn },
    });

    const initialMock = {
      request: {
        query: MyCardgroupsConnectionDocument,
        variables: { first: LIST_PAGE_SIZE, search: null },
      },
      result: { data: { myCardgroupsConnection: emptyConn } },
    };

    renderClient([initialMock], null, cache);

    await screen.findByTestId("cardgroups-empty");

    const ctaButton = screen.getByTestId("cardgroups-empty-cta");
    expect(ctaButton).toBeInTheDocument();

    await user.click(ctaButton);

    expect(await screen.findByRole("textbox", { name: /name/i })).toBeInTheDocument();
  });

  it("renders cardgroup list when query returns edges", async () => {
    const cache = new InMemoryCache();
    const conn = makeConnection([CG_1, CG_2]);
    cache.writeQuery({
      query: MyCardgroupsConnectionDocument,
      variables: { first: LIST_PAGE_SIZE, search: null },
      data: { myCardgroupsConnection: conn },
    });

    const listMock = {
      request: {
        query: MyCardgroupsConnectionDocument,
        variables: { first: LIST_PAGE_SIZE, search: null },
      },
      result: { data: { myCardgroupsConnection: conn } },
    };

    renderClient([listMock], null, cache);

    expect(await screen.findByTestId("cardgroups-list")).toBeInTheDocument();
    expect(screen.getByText("Spanish Vocab")).toBeInTheDocument();
    expect(screen.getByText("Math Formulas")).toBeInTheDocument();
  });

  it("renders no-hits state when search yields zero matches", async () => {
    const user = userEvent.setup({ delay: null });
    vi.useFakeTimers({ shouldAdvanceTime: true });

    const cache = new InMemoryCache();
    const emptyConn = makeConnection([]);
    cache.writeQuery({
      query: MyCardgroupsConnectionDocument,
      variables: { first: LIST_PAGE_SIZE, search: null },
      data: { myCardgroupsConnection: emptyConn },
    });

    const initialMock = {
      request: {
        query: MyCardgroupsConnectionDocument,
        variables: { first: LIST_PAGE_SIZE, search: null },
      },
      result: { data: { myCardgroupsConnection: emptyConn } },
    };
    const searchMock = {
      request: {
        query: MyCardgroupsConnectionDocument,
        variables: { first: LIST_PAGE_SIZE, search: "nonexistent" },
      },
      result: { data: { myCardgroupsConnection: makeConnection([]) } },
    };

    renderClient([initialMock, searchMock], null, cache);

    expect(await screen.findByTestId("cardgroups-empty")).toBeInTheDocument();

    const searchInput = screen.getByRole("searchbox");
    await user.type(searchInput, "nonexistent");

    vi.advanceTimersByTime(300);
    vi.useRealTimers();

    await waitFor(() => {
      expect(screen.getByTestId("cardgroups-empty-search")).toBeInTheDocument();
    });
    expect(screen.getByText(/No cardgroups match "nonexistent"/)).toBeInTheDocument();
  });

  async function renderFailingSearch(code: string, extraMocks: unknown[] = []) {
    const user = userEvent.setup({ delay: null });
    vi.useFakeTimers({ shouldAdvanceTime: true });

    const cache = new InMemoryCache();
    const emptyConn = makeConnection([]);
    cache.writeQuery({
      query: MyCardgroupsConnectionDocument,
      variables: { first: LIST_PAGE_SIZE, search: null },
      data: { myCardgroupsConnection: emptyConn },
    });

    const initialMock = {
      request: {
        query: MyCardgroupsConnectionDocument,
        variables: { first: LIST_PAGE_SIZE, search: null },
      },
      result: { data: { myCardgroupsConnection: emptyConn } },
    };
    const searchMock = {
      request: {
        query: MyCardgroupsConnectionDocument,
        variables: { first: LIST_PAGE_SIZE, search: "nonexistent" },
      },
      result: { errors: [new GraphQLError("boom", { extensions: { code } })] },
    };

    renderClient([initialMock, searchMock, ...extraMocks], null, cache);

    expect(await screen.findByTestId("cardgroups-empty")).toBeInTheDocument();

    await user.type(screen.getByRole("searchbox"), "nonexistent");
    vi.advanceTimersByTime(300);
    vi.useRealTimers();

    return { banner: await screen.findByTestId("cardgroups-query-error"), user };
  }

  it("renders the query-error banner, not the no-match state, when a search query fails", async () => {
    const { banner } = await renderFailingSearch("INTERNAL");

    expect(banner).toHaveTextContent(enMessages.Errors.internal);
    expect(within(banner).getByRole("button", { name: "Retry" })).toBeInTheDocument();
    expect(screen.queryByTestId("cardgroups-empty-search")).toBeNull();
    expect(screen.queryByTestId("cardgroups-empty")).toBeNull();
  });

  it("renders the sign-in banner when a search query fails with UNAUTHENTICATED", async () => {
    const { banner } = await renderFailingSearch("UNAUTHENTICATED");

    expect(banner).toHaveTextContent("Your session has expired.");
    expect(within(banner).getByRole("link", { name: "Sign in again" })).toHaveAttribute(
      "href",
      "/login",
    );
    expect(within(banner).queryByRole("button", { name: "Retry" })).toBeNull();
    expect(screen.queryByTestId("cardgroups-empty-search")).toBeNull();
  });

  it("renders the permission banner without Retry when a search query fails with FORBIDDEN", async () => {
    const { banner } = await renderFailingSearch("FORBIDDEN");

    expect(banner).toHaveTextContent("You do not have permission.");
    expect(within(banner).queryByRole("button", { name: "Retry" })).toBeNull();
    expect(screen.queryByTestId("cardgroups-empty-search")).toBeNull();
  });

  it("recovers from a failed search when the query-error Retry is clicked", async () => {
    const recoveredSearchMock = {
      request: {
        query: MyCardgroupsConnectionDocument,
        variables: { first: LIST_PAGE_SIZE, search: "nonexistent" },
      },
      result: { data: { myCardgroupsConnection: makeConnection([CG_2]) } },
    };
    const { banner, user } = await renderFailingSearch("INTERNAL", [recoveredSearchMock]);

    await user.click(within(banner).getByRole("button", { name: "Retry" }));

    expect(await screen.findByText("Math Formulas")).toBeInTheDocument();
    await waitFor(() => expect(screen.queryByTestId("cardgroups-query-error")).toBeNull());
  });

  it("debounces search input by 300ms", async () => {
    const user = userEvent.setup({ delay: null });
    vi.useFakeTimers({ shouldAdvanceTime: true });

    const cache = new InMemoryCache();
    const emptyConn = makeConnection([]);
    cache.writeQuery({
      query: MyCardgroupsConnectionDocument,
      variables: { first: LIST_PAGE_SIZE, search: null },
      data: { myCardgroupsConnection: emptyConn },
    });

    const initialMock = {
      request: {
        query: MyCardgroupsConnectionDocument,
        variables: { first: LIST_PAGE_SIZE, search: null },
      },
      result: { data: { myCardgroupsConnection: emptyConn } },
    };
    let queryCalled = false;
    const searchMock = {
      request: {
        query: MyCardgroupsConnectionDocument,
        variables: { first: LIST_PAGE_SIZE, search: "vocab" },
      },
      result: () => {
        queryCalled = true;
        return { data: { myCardgroupsConnection: makeConnection([CG_1]) } };
      },
    };

    renderClient([initialMock, searchMock], null, cache);

    expect(await screen.findByTestId("cardgroups-empty")).toBeInTheDocument();

    const searchInput = screen.getByRole("searchbox");
    await user.type(searchInput, "vocab");

    expect(queryCalled).toBe(false);

    vi.advanceTimersByTime(300);
    vi.useRealTimers();

    await waitFor(() => {
      expect(queryCalled).toBe(true);
    });
  });

  it("fetches next page when sentinel intersects", async () => {
    const cache = new InMemoryCache();
    const page1Conn = makeConnection([CG_1, CG_2], true, 3);
    cache.writeQuery({
      query: MyCardgroupsConnectionDocument,
      variables: { first: LIST_PAGE_SIZE, search: null },
      data: { myCardgroupsConnection: page1Conn },
    });

    const initialMock = {
      request: {
        query: MyCardgroupsConnectionDocument,
        variables: { first: LIST_PAGE_SIZE, search: null },
      },
      result: { data: { myCardgroupsConnection: page1Conn } },
    };

    const page2Mock = {
      request: {
        query: MyCardgroupsConnectionDocument,
        variables: {
          first: LIST_PAGE_SIZE,
          after: CG_2.id,
          withTotalCount: false,
          search: null,
        },
      },
      result: {
        data: {
          myCardgroupsConnection: makeNextPage([CG_3]),
        },
      },
    };

    renderClient([initialMock, page2Mock], null, cache);

    expect(await screen.findByText("Spanish Vocab")).toBeInTheDocument();
    expect(screen.getByText("Math Formulas")).toBeInTheDocument();

    fireIntersect();

    await waitFor(() => {
      expect(screen.getByText("Biology Notes")).toBeInTheDocument();
    });
  });

  it("halts IO loop on fetchMore error and shows retry banner, succeeds after retry", async () => {
    // The outer spy must forward calls so the leak spy can detect MockedProvider leaks.
    const consoleWarnSpy = vi.spyOn(console, "warn");

    const cache = new InMemoryCache();
    const page1Conn = makeConnection([CG_1, CG_2], true, 3);
    cache.writeQuery({
      query: MyCardgroupsConnectionDocument,
      variables: { first: LIST_PAGE_SIZE, search: null },
      data: { myCardgroupsConnection: page1Conn },
    });

    const initialMock = {
      request: {
        query: MyCardgroupsConnectionDocument,
        variables: { first: LIST_PAGE_SIZE, search: null },
      },
      result: { data: { myCardgroupsConnection: page1Conn } },
    };

    const fetchMoreVars = {
      first: LIST_PAGE_SIZE,
      after: CG_2.id,
      withTotalCount: false,
      search: null,
    };

    const errorMock = {
      request: {
        query: MyCardgroupsConnectionDocument,
        variables: fetchMoreVars,
      },
      result: {
        errors: [
          new GraphQLError("Could not load more", {
            extensions: { code: "INTERNAL" },
          }),
        ],
      },
    };
    const retryMock = {
      request: {
        query: MyCardgroupsConnectionDocument,
        variables: fetchMoreVars,
      },
      result: {
        data: {
          myCardgroupsConnection: makeNextPage([CG_3]),
        },
      },
    };

    renderClient([initialMock, errorMock, retryMock], null, cache);

    expect(await screen.findByText("Spanish Vocab")).toBeInTheDocument();

    fireIntersect();

    await waitFor(() => {
      expect(screen.getByTestId("cardgroups-fetch-more-error")).toBeInTheDocument();
    });

    // Error messages may contain user-authored content.
    const warnCall = consoleWarnSpy.mock.calls.find(
      (call) => call[0] === "[cardgroups] fetchMore failed",
    );
    expect(warnCall).toBeDefined();
    const payload = warnCall?.[1];
    expect(payload).toMatchObject({
      name: expect.any(String),
      endCursor: expect.any(String),
    });
    expect(payload).not.toHaveProperty("message");

    const retryBtn = screen.getByRole("button", { name: /retry/i });
    await userEvent.click(retryBtn);

    await waitFor(() => {
      expect(screen.getByText("Biology Notes")).toBeInTheDocument();
    });

    expect(screen.queryByTestId("cardgroups-fetch-more-error")).not.toBeInTheDocument();
  });
});

describe("<CardgroupsClient> delete — optimistic cache update and scheduleDelete", () => {
  it("optimistically removes the edge from the cache and decrements totalCount on delete", async () => {
    const user = userEvent.setup();
    vi.useFakeTimers({ shouldAdvanceTime: true });

    const cache = new InMemoryCache();
    const conn = makeConnection([CG_1, CG_2], false, 2);
    cache.writeQuery({
      query: MyCardgroupsConnectionDocument,
      variables: CARDGROUPS_DEFAULT_VARS,
      data: { myCardgroupsConnection: conn },
    });

    const deleteMock = {
      request: {
        query: DeleteCardgroupDocument,
        variables: { id: CG_1.id },
      },
      result: { data: { deleteCardgroup: true } },
    };

    const initialMock = {
      request: {
        query: MyCardgroupsConnectionDocument,
        variables: CARDGROUPS_DEFAULT_VARS,
      },
      result: { data: { myCardgroupsConnection: conn } },
    };

    renderClient([initialMock, deleteMock], null, cache);

    expect(await screen.findByText("Spanish Vocab")).toBeInTheDocument();

    const deleteBtn = screen.getByRole("button", {
      name: new RegExp(`delete cardgroup ${CG_1.name}`, "i"),
    });
    await user.click(deleteBtn);

    await waitFor(() => {
      expect(screen.queryByText("Spanish Vocab")).not.toBeInTheDocument();
    });
    expect(screen.getByText("Math Formulas")).toBeInTheDocument();

    const afterDelete = cache.readQuery({
      query: MyCardgroupsConnectionDocument,
      variables: CARDGROUPS_DEFAULT_VARS,
    });
    expect(afterDelete?.myCardgroupsConnection.edges).toHaveLength(1);
    expect(afterDelete?.myCardgroupsConnection.totalCount).toBe(1);

    vi.advanceTimersByTime(5100);
    vi.useRealTimers();

    await waitFor(() => {
      const afterCommit = cache.readQuery({
        query: MyCardgroupsConnectionDocument,
        variables: CARDGROUPS_DEFAULT_VARS,
      });
      expect(afterCommit?.myCardgroupsConnection.edges.map((e) => e.node.id)).not.toContain(
        CG_1.id,
      );
    });
  });

  it("calls scheduleDelete (shows toast) when delete is triggered", async () => {
    const user = userEvent.setup();

    const cache = new InMemoryCache();
    const conn = makeConnection([CG_1]);
    cache.writeQuery({
      query: MyCardgroupsConnectionDocument,
      variables: CARDGROUPS_DEFAULT_VARS,
      data: { myCardgroupsConnection: conn },
    });

    const initialMock = {
      request: {
        query: MyCardgroupsConnectionDocument,
        variables: CARDGROUPS_DEFAULT_VARS,
      },
      result: { data: { myCardgroupsConnection: conn } },
    };

    // The leak spy needs a mock for the pending delete.
    const deleteMock = {
      request: {
        query: DeleteCardgroupDocument,
        variables: { id: CG_1.id },
      },
      result: { data: { deleteCardgroup: true } },
    };

    vi.useFakeTimers({ shouldAdvanceTime: true });

    renderClient([initialMock, deleteMock], null, cache);

    expect(await screen.findByText("Spanish Vocab")).toBeInTheDocument();

    const deleteBtn = screen.getByRole("button", {
      name: new RegExp(`delete cardgroup ${CG_1.name}`, "i"),
    });
    await user.click(deleteBtn);

    expect(lastToastLabel).toBe(withName(enMessages.Cardgroups.cardgroupDeleted, CG_1.name));
    expect(lastUndoAction).toBeInstanceOf(Function);

    // A pending timer would register as a leak.
    vi.advanceTimersByTime(5100);
    vi.useRealTimers();
    await waitFor(() => {});
  });

  it("renders the undo-toast label in the active locale with the {name} argument", async () => {
    const user = userEvent.setup();

    const cache = new InMemoryCache();
    const conn = makeConnection([CG_1]);
    cache.writeQuery({
      query: MyCardgroupsConnectionDocument,
      variables: CARDGROUPS_DEFAULT_VARS,
      data: { myCardgroupsConnection: conn },
    });

    const initialMock = {
      request: { query: MyCardgroupsConnectionDocument, variables: CARDGROUPS_DEFAULT_VARS },
      result: { data: { myCardgroupsConnection: conn } },
    };
    const deleteMock = {
      request: { query: DeleteCardgroupDocument, variables: { id: CG_1.id } },
      result: { data: { deleteCardgroup: true } },
    };

    vi.useFakeTimers({ shouldAdvanceTime: true });

    renderClient([initialMock, deleteMock], null, cache, {
      locale: "ja",
      messages: jaMessages,
    });

    expect(await screen.findByText("Spanish Vocab")).toBeInTheDocument();

    await user.click(
      screen.getByRole("button", {
        name: withName(jaMessages.Cardgroups.deleteAriaLabel, CG_1.name),
      }),
    );

    expect(lastToastLabel).toBe(withName(jaMessages.Cardgroups.cardgroupDeleted, CG_1.name));

    vi.advanceTimersByTime(5100);
    vi.useRealTimers();
    await waitFor(() => {});
  });

  it("shows an error toast and restores row when commit fails with FORBIDDEN", async () => {
    const user = userEvent.setup();
    vi.useFakeTimers({ shouldAdvanceTime: true });

    const cache = new InMemoryCache();
    const conn = makeConnection([CG_1, CG_2], false, 2);
    cache.writeQuery({
      query: MyCardgroupsConnectionDocument,
      variables: CARDGROUPS_DEFAULT_VARS,
      data: { myCardgroupsConnection: conn },
    });

    const initialMock = {
      request: {
        query: MyCardgroupsConnectionDocument,
        variables: CARDGROUPS_DEFAULT_VARS,
      },
      result: { data: { myCardgroupsConnection: conn } },
    };

    const forbiddenMock = {
      request: {
        query: DeleteCardgroupDocument,
        variables: { id: CG_1.id },
      },
      result: {
        errors: [
          new GraphQLError("Forbidden", {
            extensions: { code: "FORBIDDEN" },
          }),
        ],
      },
    };

    renderClient([initialMock, forbiddenMock], null, cache);

    expect(await screen.findByText("Spanish Vocab")).toBeInTheDocument();

    const deleteBtn = screen.getByRole("button", {
      name: new RegExp(`delete cardgroup ${CG_1.name}`, "i"),
    });
    await user.click(deleteBtn);

    await waitFor(() => {
      expect(screen.queryByText("Spanish Vocab")).not.toBeInTheDocument();
    });

    act(() => vi.advanceTimersByTime(5100));
    vi.useRealTimers();

    await waitFor(() => {
      expect(screen.getByText("Spanish Vocab")).toBeInTheDocument();
    });

    expect(toast.error).toHaveBeenCalledWith(enMessages.Errors.forbidden);
    expect(toast.error).not.toHaveBeenCalledWith("Forbidden");
  });

  it("restores the edge in the cache when Undo is invoked within the window", async () => {
    const user = userEvent.setup();
    vi.useFakeTimers({ shouldAdvanceTime: true });

    const cache = new InMemoryCache();
    const conn = makeConnection([CG_1, CG_2], false, 2);
    cache.writeQuery({
      query: MyCardgroupsConnectionDocument,
      variables: CARDGROUPS_DEFAULT_VARS,
      data: { myCardgroupsConnection: conn },
    });

    const initialMock = {
      request: {
        query: MyCardgroupsConnectionDocument,
        variables: CARDGROUPS_DEFAULT_VARS,
      },
      result: { data: { myCardgroupsConnection: conn } },
    };

    renderClient([initialMock], null, cache);

    expect(await screen.findByText("Spanish Vocab")).toBeInTheDocument();

    const deleteBtn = screen.getByRole("button", {
      name: new RegExp(`delete cardgroup ${CG_1.name}`, "i"),
    });
    await user.click(deleteBtn);

    await waitFor(() => {
      expect(screen.queryByText("Spanish Vocab")).not.toBeInTheDocument();
    });

    expect(lastUndoAction).toBeInstanceOf(Function);
    lastUndoAction?.();

    await waitFor(() => {
      const afterUndo = cache.readQuery({
        query: MyCardgroupsConnectionDocument,
        variables: CARDGROUPS_DEFAULT_VARS,
      });
      expect(afterUndo?.myCardgroupsConnection.edges).toHaveLength(2);
      expect(afterUndo?.myCardgroupsConnection.totalCount).toBe(2);
    });

    vi.useRealTimers();
  });

  function renderOverlappingDeletes(mocks: unknown[] = []) {
    const cache = new InMemoryCache();
    cache.writeQuery({
      query: MyCardgroupsConnectionDocument,
      variables: CARDGROUPS_DEFAULT_VARS,
      data: { myCardgroupsConnection: makeConnection([CG_1, CG_2, CG_3]) },
    });
    renderClient(mocks, null, cache);
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime.bind(vi) });
    const rowButton = (row: typeof CG_1) =>
      screen.getByRole("button", { name: `Delete cardgroup ${row.name}` });
    return {
      deleteRow: (row: typeof CG_1) => user.click(rowButton(row)),
      expectRows: (...rows: (typeof CG_1)[]) =>
        expect(screen.getAllByRole("button", { name: /^delete cardgroup /i })).toEqual(
          rows.map(rowButton),
        ),
    };
  }

  it("undoing two overlapping deletes restores both rows", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    const { deleteRow, expectRows } = renderOverlappingDeletes();

    await deleteRow(CG_1);
    const undoFirst = lastUndoAction;
    await deleteRow(CG_3);
    const undoThird = lastUndoAction;
    await waitFor(() => expectRows(CG_2));
    expect(undoFirst).toBeTypeOf("function");
    expect(undoThird).toBeTypeOf("function");

    act(() => undoFirst?.());
    await waitFor(() => expectRows(CG_1, CG_2));
    act(() => undoThird?.());
    await waitFor(() => expectRows(CG_1, CG_2, CG_3));
  });

  it("a failed commit restores only its own row", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    const successfulDelete = vi.fn(() => ({ data: { deleteCardgroup: true } }));
    const { deleteRow, expectRows } = renderOverlappingDeletes([
      {
        request: { query: DeleteCardgroupDocument, variables: { id: CG_2.id } },
        delay: 6000,
        result: { errors: [new GraphQLError("Forbidden", { extensions: { code: "FORBIDDEN" } })] },
      },
      {
        request: { query: DeleteCardgroupDocument, variables: { id: CG_1.id } },
        delay: 0,
        result: successfulDelete,
      },
    ]);

    await deleteRow(CG_2);
    await act(() => vi.advanceTimersByTimeAsync(5000));
    await deleteRow(CG_1);
    await act(() => vi.advanceTimersByTimeAsync(5100));
    expect(successfulDelete).toHaveBeenCalledOnce();
    expectRows(CG_3);

    await act(() => vi.advanceTimersByTimeAsync(1000));
    expect(toast.error).toHaveBeenCalledWith(enMessages.Errors.forbidden);
    expect(toast.error).not.toHaveBeenCalledWith("Forbidden");
    expectRows(CG_2, CG_3);
  });

  it("the SSR seed skips decks that are still being deleted", () => {
    const cache = new InMemoryCache();
    const initialConnection = makeConnection([CG_1, CG_2], false, 5);

    const ui = (showList: boolean) => (
      <MockedProvider cache={cache}>
        <UndoDeleteProvider>
          {showList ? (
            <CardgroupsClient initialConnection={initialConnection} />
          ) : (
            <ScheduleDeleteButton />
          )}
        </UndoDeleteProvider>
      </MockedProvider>
    );

    vi.useFakeTimers();
    const { rerender } = renderWithIntl(ui(false));
    act(() => screen.getByRole("button", { name: "Schedule delete" }).click());
    rerender(ui(true));

    expect(screen.queryByText(CG_1.name)).not.toBeInTheDocument();
    expect(screen.getByText(CG_2.name)).toBeInTheDocument();
    const seeded = cache.readQuery({
      query: MyCardgroupsConnectionDocument,
      variables: CARDGROUPS_DEFAULT_VARS,
    });
    expect(seeded?.myCardgroupsConnection).toMatchObject({
      edges: [cgEdge(CG_2)],
      totalCount: 4,
    });
    act(() => lastUndoAction?.());
  });

  it("deleting under an active search also removes the row from the default variant", async () => {
    const user = userEvent.setup({ delay: null });
    vi.useFakeTimers({ shouldAdvanceTime: true });

    const cache = new InMemoryCache();
    const searchVars = { ...CARDGROUPS_DEFAULT_VARS, search: "Spanish" };

    const searchConn = makeConnection([CG_1], false, 1);
    cache.writeQuery({
      query: MyCardgroupsConnectionDocument,
      variables: searchVars,
      data: { myCardgroupsConnection: searchConn },
    });

    const defaultConn = makeConnection([CG_1, CG_2], false, 2);
    cache.writeQuery({
      query: MyCardgroupsConnectionDocument,
      variables: CARDGROUPS_DEFAULT_VARS,
      data: { myCardgroupsConnection: defaultConn },
    });

    const initialMock = {
      request: { query: MyCardgroupsConnectionDocument, variables: CARDGROUPS_DEFAULT_VARS },
      result: { data: { myCardgroupsConnection: defaultConn } },
    };
    const searchMock = {
      request: { query: MyCardgroupsConnectionDocument, variables: searchVars },
      result: { data: { myCardgroupsConnection: searchConn } },
    };
    const deleteMock = {
      request: { query: DeleteCardgroupDocument, variables: { id: CG_1.id } },
      result: { data: { deleteCardgroup: true } },
    };

    renderClient([initialMock, searchMock, deleteMock], null, cache);

    const searchInput = screen.getByRole("searchbox");
    await user.type(searchInput, "Spanish");
    await act(() => vi.advanceTimersByTimeAsync(300));

    await waitFor(() => {
      expect(screen.getByText("Spanish Vocab")).toBeInTheDocument();
    });

    const deleteBtn = screen.getByRole("button", {
      name: new RegExp(`delete cardgroup ${CG_1.name}`, "i"),
    });
    await user.click(deleteBtn);

    await waitFor(() => {
      expect(screen.queryByText("Spanish Vocab")).not.toBeInTheDocument();
    });

    const searchAfter = cache.readQuery({
      query: MyCardgroupsConnectionDocument,
      variables: searchVars,
    });
    expect(searchAfter?.myCardgroupsConnection.edges).toHaveLength(0);
    expect(searchAfter?.myCardgroupsConnection.totalCount).toBe(0);

    const defaultAfter = cache.readQuery({
      query: MyCardgroupsConnectionDocument,
      variables: CARDGROUPS_DEFAULT_VARS,
    });
    expect(defaultAfter?.myCardgroupsConnection.edges).toEqual([cgEdge(CG_2)]);
    expect(defaultAfter?.myCardgroupsConnection.totalCount).toBe(1);

    await act(() => vi.advanceTimersByTimeAsync(5100));
  });
});

describe("<CardgroupsClient> mobile search takeover", () => {
  it("opens the takeover on flamingo:open-search and renders the input", async () => {
    renderClient([], makeConnection([CG_1]));
    await screen.findByText("Spanish Vocab");

    expect(screen.queryByTestId("search-takeover")).not.toBeInTheDocument();

    act(() => {
      window.dispatchEvent(new CustomEvent("flamingo:open-search"));
    });

    expect(screen.getByTestId("search-takeover")).toBeInTheDocument();
    expect(screen.getByTestId("search-takeover-input")).toBeInTheDocument();
  });

  it("dispatches flamingo:search-state on mount with active:false, visible:false", () => {
    const detail = vi.fn();
    function onState(e: Event) {
      detail((e as CustomEvent).detail);
    }
    window.addEventListener("flamingo:search-state", onState);
    renderClient([], makeConnection([CG_1]));
    expect(detail).toHaveBeenCalledWith({ active: false, visible: false });
    window.removeEventListener("flamingo:search-state", onState);
  });
});

describe("<CardgroupsClient> create drawer — limit reached", () => {
  it("shows the dedicated limit-error banner and not the unexpected-error banner when CardgroupLimitReachedError is returned", async () => {
    const user = userEvent.setup();

    const cache = new InMemoryCache();
    const emptyConn = makeConnection([]);
    cache.writeQuery({
      query: MyCardgroupsConnectionDocument,
      variables: { first: LIST_PAGE_SIZE, search: null },
      data: { myCardgroupsConnection: emptyConn },
    });

    const initialMock = {
      request: {
        query: MyCardgroupsConnectionDocument,
        variables: { first: LIST_PAGE_SIZE, search: null },
      },
      result: { data: { myCardgroupsConnection: emptyConn } },
    };

    const limitMock = {
      request: {
        query: CreateCardgroupDocument,
        variables: { input: { name: "Over Limit" } },
      },
      result: () => ({
        data: {
          createCardgroup: {
            __typename: "CardgroupLimitReachedError" as const,
            message: "cardgroup limit reached",
            limit: 5,
            current: 5,
          },
        },
      }),
    };

    renderClient([initialMock, limitMock], null, cache);

    await screen.findByTestId("cardgroups-header-new-btn");

    act(() => {
      window.dispatchEvent(new CustomEvent("flamingo:add-cardgroup", { cancelable: true }));
    });

    const nameInput = await screen.findByRole("textbox", { name: /name/i });
    await user.type(nameInput, "Over Limit");
    await user.click(screen.getByRole("button", { name: /create/i }));

    await waitFor(() => {
      expect(screen.getByTestId("cardgroup-create-limit-error")).toBeInTheDocument();
    });
    expect(screen.getByTestId("cardgroup-create-limit-error")).toHaveTextContent(
      "You already have 5 card groups (maximum 5).",
    );

    expect(screen.queryByTestId("cardgroup-create-unexpected-error")).not.toBeInTheDocument();
  });
});
