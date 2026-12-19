// @vitest-environment happy-dom
import { CombinedGraphQLErrors } from "@apollo/client/errors";
import { screen } from "@testing-library/react";
import { createRef } from "react";
import { describe, expect, it, vi } from "vitest";
import type { UseHeaderTakeoverSearchResult } from "@/hooks/use-header-takeover-search";
import { renderWithIntl } from "@/test/render-with-intl";
import { PaginatedListScreen } from "./paginated-list-screen";

// A minimal useHeaderTakeoverSearch stand-in — the shell only reads query, searchOpen,
// input and the three callbacks off it, so the fake covers the full shape.
function makeSearch(
  overrides: Partial<UseHeaderTakeoverSearchResult> = {},
): UseHeaderTakeoverSearchResult {
  return {
    input: "",
    query: null,
    setInput: vi.fn(),
    clear: vi.fn(),
    searchOpen: false,
    closeSearch: vi.fn(),
    ...overrides,
  };
}

type ShellProps = Parameters<typeof PaginatedListScreen>[0];

function renderShell(
  overrides: Partial<Omit<ShellProps, "connection">> & {
    connection?: Partial<ShellProps["connection"]>;
  } = {},
) {
  const props: ShellProps = {
    search: {
      search: makeSearch(overrides.search?.search),
      placeholder: "Search decks",
      ariaLabel: "Search decks",
    },
    desktopSearch: <div data-testid="demo-desktop-search">desktop search</div>,
    title: "Demo title",
    copy: {
      loadingMore: "Loading more…",
      viewForbidden: "No permission",
      sessionExpired: "Session expired.",
      signInAgain: "Sign in again",
      retry: "Retry",
    },
    firstLoad: { mode: "inline", label: "Loading…" },
    emptyState: <p data-testid="demo-empty">No items yet</p>,
    emptySearchState: <p data-testid="demo-empty-search">No matches</p>,
    testIdPrefix: "demo",
    children: <ul data-testid="demo-list">list</ul>,
    ...overrides,
    connection: {
      edges: [{}],
      pageInfo: { hasNextPage: true },
      totalCount: 7,
      initialLoading: false,
      sentinelRef: createRef<HTMLDivElement>(),
      fetchMoreError: null,
      retryFetchMore: vi.fn(),
      fetchingMore: false,
      queryError: undefined,
      refetch: vi.fn(),
      ...overrides.connection,
    },
  };
  const view = renderWithIntl(<PaginatedListScreen {...props} />);
  return { ...view, props };
}

function searchProps(query: string) {
  return { search: makeSearch({ query }), placeholder: "Search decks", ariaLabel: "Search decks" };
}

describe("<PaginatedListScreen>", () => {
  it("renders the header title, count pill, and desktop search toolbar", () => {
    renderShell();

    expect(screen.getByText("Demo title")).toBeInTheDocument();
    expect(screen.getByText("7 total")).toBeInTheDocument();
    expect(screen.getByTestId("demo-desktop-search")).toBeInTheDocument();
  });

  it("shows the first-load line and suppresses the empty branches while loading", () => {
    renderShell({ connection: { initialLoading: true, edges: [] } });

    const loading = screen.getByTestId("demo-loading");
    expect(loading).toBeInTheDocument();
    expect(loading).toHaveTextContent("Loading…");
    expect(screen.queryByTestId("demo-empty")).not.toBeInTheDocument();
    expect(screen.queryByTestId("demo-empty-search")).not.toBeInTheDocument();
  });

  it("shows the empty state when isEmpty and no active search", () => {
    renderShell({ connection: { edges: [] } });

    expect(screen.getByTestId("demo-empty")).toBeInTheDocument();
    expect(screen.queryByTestId("demo-empty-search")).not.toBeInTheDocument();
    expect(screen.queryByTestId("demo-loading")).not.toBeInTheDocument();
  });

  it("shows the no-match state when isEmpty and a search is active", () => {
    renderShell({ connection: { edges: [] }, search: searchProps("abc") });

    expect(screen.getByTestId("demo-empty-search")).toBeInTheDocument();
    expect(screen.queryByTestId("demo-empty")).not.toBeInTheDocument();
    expect(screen.queryByTestId("demo-loading")).not.toBeInTheDocument();
  });

  it("renders children (the list) and no trio branches when not empty", () => {
    renderShell();

    expect(screen.getByTestId("demo-list")).toBeInTheDocument();
    expect(screen.queryByTestId("demo-empty")).not.toBeInTheDocument();
    expect(screen.queryByTestId("demo-empty-search")).not.toBeInTheDocument();
    expect(screen.queryByTestId("demo-loading")).not.toBeInTheDocument();
  });

  it("wires the footer with the prefixed sentinel and attaches the ref", () => {
    const sentinelRef = createRef<HTMLDivElement>();
    renderShell({
      connection: { sentinelRef, fetchMoreError: "boom" },
    });

    const sentinel = screen.getByTestId("demo-sentinel");
    expect(sentinel).toBeInTheDocument();
    expect(sentinelRef.current).toBe(sentinel);
    // fetchMoreError drives the prefixed error banner.
    expect(screen.getByTestId("demo-fetch-more-error")).toHaveTextContent("boom");
  });

  it("renders the query-error banner and suppresses the empty state when a query error is present", () => {
    renderShell({
      connection: {
        edges: [],
        queryError: new CombinedGraphQLErrors({ errors: [{ message: "boom" }] }),
      },
    });

    expect(screen.getByTestId("demo-query-error")).toHaveTextContent("boom");
    expect(screen.queryByTestId("demo-empty")).toBeNull();
  });

  it("suppresses the no-match state when a query error is present", () => {
    renderShell({
      search: searchProps("abc"),
      connection: {
        edges: [],
        queryError: new CombinedGraphQLErrors({
          errors: [{ message: "Expired", extensions: { code: "UNAUTHENTICATED" } }],
        }),
      },
    });

    expect(screen.getByTestId("demo-query-error")).toBeInTheDocument();
    expect(screen.queryByTestId("demo-empty-search")).toBeNull();
  });

  it("keeps the mobile takeover bar closed while search.searchOpen is false", () => {
    renderShell({
      search: {
        search: makeSearch({ searchOpen: false }),
        placeholder: "Search decks",
        ariaLabel: "Search decks",
      },
    });
    expect(screen.queryByTestId("search-takeover")).not.toBeInTheDocument();
  });

  it("renders the mobile takeover bar when search.searchOpen is true", () => {
    renderShell({
      search: {
        search: makeSearch({ searchOpen: true }),
        placeholder: "Search decks",
        ariaLabel: "Search decks",
      },
    });

    expect(screen.getByTestId("search-takeover")).toBeInTheDocument();
    expect(screen.getByTestId("search-takeover-input")).toBeInTheDocument();
  });

  it("page mode renders only the skeleton during the first load", () => {
    const { container } = renderShell({
      firstLoad: { mode: "page", skeleton: <div data-testid="skeleton" /> },
      connection: { initialLoading: true, edges: [] },
    });
    expect(container.childNodes).toHaveLength(1);
    expect(container.firstChild).toBe(screen.getByTestId("skeleton"));
  });

  it("page mode keeps the children mounted during a refetch", () => {
    const { props, rerender } = renderShell({
      firstLoad: { mode: "page", skeleton: <div data-testid="skeleton" /> },
    });
    const list = screen.getByTestId("demo-list");
    // During a refetch the hook can lose cached edges while initialLoading stays false.
    rerender(<PaginatedListScreen {...props} connection={{ ...props.connection, edges: [] }} />);
    expect(screen.getByTestId("demo-list")).toBe(list);
    expect(screen.queryByTestId("skeleton")).toBeNull();
  });

  it("derives the empty-search branch from the search query", () => {
    const { props, rerender } = renderShell({ connection: { edges: [] }, search: searchProps("") });
    expect(screen.getByTestId("demo-empty")).toBeInTheDocument();
    rerender(<PaginatedListScreen {...props} search={searchProps("deck")} />);
    expect(screen.getByTestId("demo-empty-search")).toBeInTheDocument();
    expect(screen.queryByTestId("demo-empty")).toBeNull();
  });
});
