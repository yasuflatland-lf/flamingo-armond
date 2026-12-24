// @vitest-environment happy-dom

import { InMemoryCache } from "@apollo/client";
import { CombinedGraphQLErrors } from "@apollo/client/errors";
import type { MockedResponse } from "@apollo/client/testing";
import { MockedProvider } from "@apollo/client/testing/react";
import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { headers } from "next/headers";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { CARDGROUPS_DEFAULT_VARS } from "@/features/cardgroups/documents";
import { CreateCardgroupDocument, MyCardgroupsConnectionDocument } from "@/generated/graphql";
import { renderWithIntl } from "@/test/render-with-intl";
import enMessages from "../../../../messages/en.json";
import { NewCardgroupClient } from "./new-cardgroup-client";
import NewCardgroupPage from "./page";

const mockPush = vi.fn();
const mockRefresh = vi.fn();
const mockRedirect = vi.fn((path: string) => {
  throw new Error(`REDIRECT:${path}`);
});
vi.mock("next/navigation", () => ({
  useRouter: () => ({ push: mockPush, refresh: mockRefresh }),
  redirect: (path: string) => mockRedirect(path),
}));

vi.mock("next/link", () => ({
  default: ({ href, children, ...rest }: { href: string; children: React.ReactNode }) => (
    <a href={href} {...rest}>
      {children}
    </a>
  ),
}));

vi.mock("next/headers", () => ({
  headers: vi.fn(async () => new Headers({ "x-auth-status": "authenticated" })),
}));

const CREATED_CARDGROUP = {
  __typename: "Cardgroup" as const,
  id: "cg-42",
  name: "My New Group",
  updatedAt: "2026-04-30T00:00:00Z",
};

// Apollo Client v4 surfaces mutation errors as CombinedGraphQLErrors here.
function makeCodedError(code: string): CombinedGraphQLErrors {
  return new CombinedGraphQLErrors({
    errors: [{ message: "transport", extensions: { code } }],
  });
}

function makeCreateMock(name: string, onCalled?: () => void) {
  return {
    request: {
      query: CreateCardgroupDocument,
      variables: { input: { name } },
    },
    result: () => {
      onCalled?.();
      return {
        data: {
          createCardgroup: {
            __typename: "CreateCardgroupSuccess" as const,
            cardgroup: { ...CREATED_CARDGROUP, name },
          },
        },
      };
    },
  };
}

function renderPage(
  mocks: MockedResponse[] = [],
  cache?: InMemoryCache,
  returnTo: string | null = null,
) {
  renderWithIntl(
    <MockedProvider mocks={mocks} cache={cache}>
      <NewCardgroupClient returnTo={returnTo} />
    </MockedProvider>,
  );
}

describe("<NewCardgroupPage> (client)", () => {
  afterEach(() => {
    mockPush.mockClear();
    mockRefresh.mockClear();
  });

  it("renders form with empty name by default", () => {
    renderPage();
    expect(screen.getByRole("textbox")).toHaveValue("");
    expect(screen.getByRole("button", { name: /create/i })).toBeInTheDocument();
  });

  it("renders page header without a back link", () => {
    renderPage();
    expect(screen.getByRole("heading", { name: /new cardgroup/i })).toBeInTheDocument();
    expect(screen.queryByRole("link", { name: /back/i })).not.toBeInTheDocument();
  });

  it("welcome mode renders the welcome H1 and hides Back / 'New cardgroup'", () => {
    renderWithIntl(
      <MockedProvider mocks={[]}>
        <NewCardgroupClient showWelcome returnTo={null} />
      </MockedProvider>,
    );
    expect(
      screen.getByRole("heading", { level: 1, name: /welcome.*first cardgroup/i }),
    ).toBeInTheDocument();
    expect(screen.queryByRole("link", { name: /back/i })).not.toBeInTheDocument();
    expect(screen.queryByRole("heading", { name: /^new cardgroup$/i })).not.toBeInTheDocument();
  });

  it("CreateCardgroupSuccess — submits valid name, navigates to the cardgroup edit page, writes cache", async () => {
    const user = userEvent.setup();
    const mutationCalled = vi.fn();

    renderPage([makeCreateMock("My New Group", mutationCalled)]);

    await user.type(screen.getByRole("textbox"), "My New Group");
    await user.click(screen.getByRole("button", { name: /create/i }));

    await waitFor(() => {
      expect(mutationCalled).toHaveBeenCalledOnce();
    });
    expect(mockPush).toHaveBeenCalledWith(`/cardgroups/${CREATED_CARDGROUP.id}/edit`);
    expect(mockRefresh).toHaveBeenCalledOnce();
  });

  it("InputValidationError — shows inline field error, no navigation", async () => {
    const user = userEvent.setup();

    const mocks = [
      {
        request: {
          query: CreateCardgroupDocument,
          variables: { input: { name: "Bad Name" } },
        },
        result: () => ({
          data: {
            createCardgroup: {
              __typename: "InputValidationError" as const,
              field: "name",
              message: "name already exists",
            },
          },
        }),
      },
    ];

    renderPage(mocks);

    await user.type(screen.getByRole("textbox"), "Bad Name");
    await user.click(screen.getByRole("button", { name: /create/i }));

    await waitFor(() => {
      expect(screen.getByText(enMessages.Validation.rejected)).toBeInTheDocument();
      expect(screen.queryByText("name already exists")).not.toBeInTheDocument();
    });
    expect(screen.getAllByText(enMessages.Validation.rejected)).toHaveLength(1);
    const fieldRow = screen.getByRole("textbox").parentElement as HTMLElement;
    expect(within(fieldRow).getByText(enMessages.Validation.rejected)).toBeInTheDocument();
    expect(mockPush).not.toHaveBeenCalled();
    expect(mockRefresh).not.toHaveBeenCalled();
  });

  it("InputValidationError — does not write to the MyCardgroupsConnection cache (regression guard)", async () => {
    const user = userEvent.setup();

    const cache = new InMemoryCache();

    const mocks = [
      {
        request: {
          query: CreateCardgroupDocument,
          variables: { input: { name: "Bad Name" } },
        },
        result: () => ({
          data: {
            createCardgroup: {
              __typename: "InputValidationError" as const,
              field: "name",
              message: "name already exists",
            },
          },
        }),
      },
    ];

    renderWithIntl(
      <MockedProvider mocks={mocks} cache={cache}>
        <NewCardgroupClient returnTo={null} />
      </MockedProvider>,
    );

    await user.type(screen.getByRole("textbox"), "Bad Name");
    await user.click(screen.getByRole("button", { name: /create/i }));

    await waitFor(() => {
      expect(screen.getByText(enMessages.Validation.rejected)).toBeInTheDocument();
      expect(screen.queryByText("name already exists")).not.toBeInTheDocument();
    });

    const result = cache.readQuery({
      query: MyCardgroupsConnectionDocument,
      variables: CARDGROUPS_DEFAULT_VARS,
    });
    expect(result).toBeNull();
  });

  it("UNAUTHENTICATED transport rejection — shows session-expired banner with login link, no navigation", async () => {
    const user = userEvent.setup();

    const mocks = [
      {
        request: {
          query: CreateCardgroupDocument,
          variables: { input: { name: "My Group" } },
        },
        error: makeCodedError("UNAUTHENTICATED"),
      },
    ];

    const warnSpy = vi.spyOn(console, "warn").mockImplementation(() => {});
    try {
      renderPage(mocks);

      await user.type(screen.getByRole("textbox"), "My Group");
      await user.click(screen.getByRole("button", { name: /create/i }));

      await waitFor(() => {
        expect(screen.getByTestId("cardgroup-new-auth-error")).toBeInTheDocument();
      });
      const banner = screen.getByTestId("cardgroup-new-auth-error");
      expect(banner).toHaveTextContent(/session has expired/i);
      const signIn = within(banner).getByRole("link", { name: /sign in again/i });
      expect(signIn).toHaveAttribute("href", "/login");

      expect(mockPush).not.toHaveBeenCalled();
      expect(mockRefresh).not.toHaveBeenCalled();
      expect(warnSpy).not.toHaveBeenCalled();
    } finally {
      warnSpy.mockRestore();
    }
  });

  it("FORBIDDEN transport rejection — shows permission banner with login link, no navigation", async () => {
    const user = userEvent.setup();

    const mocks = [
      {
        request: {
          query: CreateCardgroupDocument,
          variables: { input: { name: "My Group" } },
        },
        error: makeCodedError("FORBIDDEN"),
      },
    ];

    const warnSpy = vi.spyOn(console, "warn").mockImplementation(() => {});
    try {
      renderPage(mocks);

      await user.type(screen.getByRole("textbox"), "My Group");
      await user.click(screen.getByRole("button", { name: /create/i }));

      await waitFor(() => {
        expect(screen.getByTestId("cardgroup-new-auth-error")).toBeInTheDocument();
      });
      expect(screen.getByTestId("cardgroup-new-auth-error")).toHaveTextContent(
        /do not have permission/i,
      );

      expect(mockPush).not.toHaveBeenCalled();
      expect(mockRefresh).not.toHaveBeenCalled();
      expect(warnSpy).not.toHaveBeenCalled();
    } finally {
      warnSpy.mockRestore();
    }
  });

  it("network failure — shows the generic banner, no navigation, and logs no message", async () => {
    const user = userEvent.setup();

    const networkError = new Error("network down");
    const mocks = [
      {
        request: {
          query: CreateCardgroupDocument,
          variables: { input: { name: "My Group" } },
        },
        error: networkError,
      },
    ];

    const warnSpy = vi.spyOn(console, "warn").mockImplementation(() => {});
    try {
      renderPage(mocks);

      await user.type(screen.getByRole("textbox"), "My Group");
      await user.click(screen.getByRole("button", { name: /create/i }));

      await waitFor(() => expect(warnSpy).toHaveBeenCalled());

      expect(mockPush).not.toHaveBeenCalled();
      expect(mockRefresh).not.toHaveBeenCalled();
      expect(screen.queryByTestId("cardgroup-new-auth-error")).not.toBeInTheDocument();
      expect(screen.getByTestId("cardgroup-new-unexpected-payload-error")).toHaveTextContent(
        "Something went wrong",
      );

      // Backend error messages may echo user input.
      expect(warnSpy).not.toHaveBeenCalledWith(
        expect.anything(),
        expect.objectContaining({ message: expect.anything() }),
      );
      expect(warnSpy).toHaveBeenCalledWith(
        expect.stringContaining("createCardgroup rejected"),
        expect.objectContaining({ name: "Error", codes: [] }),
      );
    } finally {
      warnSpy.mockRestore();
    }
  });

  it("unexpected __typename — warns and shows degraded banner, no navigation", async () => {
    const user = userEvent.setup();

    const mocks = [
      {
        request: {
          query: CreateCardgroupDocument,
          variables: { input: { name: "My Group" } },
        },
        result: () => ({
          data: {
            createCardgroup: {
              __typename: "FutureVariantClientDidNotKnowAbout",
            } as never,
          },
        }),
      },
    ];

    const warnSpy = vi.spyOn(console, "warn").mockImplementation(() => {});
    try {
      renderPage(mocks);

      await user.type(screen.getByRole("textbox"), "My Group");
      await user.click(screen.getByRole("button", { name: /create/i }));

      await waitFor(() => expect(warnSpy).toHaveBeenCalled());

      expect(screen.getByTestId("cardgroup-new-unexpected-payload-error")).toBeInTheDocument();
      expect(screen.getByTestId("cardgroup-new-unexpected-payload-error")).toHaveTextContent(
        /something went wrong/i,
      );

      expect(mockPush).not.toHaveBeenCalled();
      expect(mockRefresh).not.toHaveBeenCalled();

      expect(warnSpy).toHaveBeenCalledWith(
        expect.stringContaining("unexpected createCardgroup payload"),
        expect.objectContaining({ typename: "FutureVariantClientDidNotKnowAbout" }),
      );
    } finally {
      warnSpy.mockRestore();
    }
  });

  it("CardgroupLimitReachedError — shows limit banner with localized message, no navigation", async () => {
    const user = userEvent.setup();

    const mocks = [
      {
        request: {
          query: CreateCardgroupDocument,
          variables: { input: { name: "My Group" } },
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
      },
    ];

    renderPage(mocks);

    await user.type(screen.getByRole("textbox"), "My Group");
    await user.click(screen.getByRole("button", { name: /create/i }));

    await waitFor(() => {
      expect(screen.getByTestId("cardgroup-new-limit-error")).toBeInTheDocument();
    });
    expect(screen.getByTestId("cardgroup-new-limit-error")).toHaveTextContent(
      "You already have 5 card groups (maximum 5).",
    );
    expect(mockPush).not.toHaveBeenCalled();
    expect(mockRefresh).not.toHaveBeenCalled();
    expect(screen.queryByTestId("cardgroup-new-unexpected-payload-error")).not.toBeInTheDocument();
  });

  it("null createCardgroup payload (partial-response null bubble) — warns and shows degraded banner", async () => {
    const user = userEvent.setup();

    const mocks = [
      {
        request: {
          query: CreateCardgroupDocument,
          variables: { input: { name: "My Group" } },
        },
        result: () => ({
          data: { createCardgroup: null as never },
        }),
      },
    ];

    const warnSpy = vi.spyOn(console, "warn").mockImplementation(() => {});
    try {
      renderPage(mocks);

      await user.type(screen.getByRole("textbox"), "My Group");
      await user.click(screen.getByRole("button", { name: /create/i }));

      await waitFor(() => expect(warnSpy).toHaveBeenCalled());

      expect(screen.getByTestId("cardgroup-new-unexpected-payload-error")).toBeInTheDocument();
      expect(screen.getByTestId("cardgroup-new-unexpected-payload-error")).toHaveTextContent(
        /something went wrong/i,
      );

      expect(mockPush).not.toHaveBeenCalled();
      expect(mockRefresh).not.toHaveBeenCalled();

      expect(warnSpy).toHaveBeenCalledWith(
        expect.stringContaining("unexpected createCardgroup payload"),
        expect.objectContaining({ typename: null }),
      );
    } finally {
      warnSpy.mockRestore();
    }
  });

  it("cold-cache — seeds a minimal MyCardgroupsConnection via the update callback", async () => {
    const user = userEvent.setup();

    const cache = new InMemoryCache();

    renderPage([makeCreateMock("Cold Cache Group")], cache);

    await user.type(screen.getByRole("textbox"), "Cold Cache Group");
    await user.click(screen.getByRole("button", { name: /create/i }));

    await waitFor(() => {
      expect(mockPush).toHaveBeenCalledWith(`/cardgroups/${CREATED_CARDGROUP.id}/edit`);
    });

    const result = cache.readQuery({
      query: MyCardgroupsConnectionDocument,
      variables: CARDGROUPS_DEFAULT_VARS,
    });
    expect(result?.myCardgroupsConnection.edges).toHaveLength(1);
    expect(result?.myCardgroupsConnection.edges[0]).toMatchObject({
      cursor: CREATED_CARDGROUP.id,
      node: { id: CREATED_CARDGROUP.id, name: "Cold Cache Group" },
    });
    expect(result?.myCardgroupsConnection.pageInfo.hasNextPage).toBe(false);
    expect(result?.myCardgroupsConnection.totalCount).toBe(1);
  });

  it("warm-cache — prepends the new cardgroup edge and increments totalCount", async () => {
    const user = userEvent.setup();

    const EXISTING_CARDGROUP = {
      __typename: "Cardgroup" as const,
      id: "cg-existing-1",
      name: "Existing Group",
      updatedAt: "2026-01-01T00:00:00Z",
    };

    const cache = new InMemoryCache();
    cache.writeQuery({
      query: MyCardgroupsConnectionDocument,
      variables: CARDGROUPS_DEFAULT_VARS,
      data: {
        myCardgroupsConnection: {
          __typename: "CardgroupConnection" as const,
          edges: [
            {
              __typename: "CardgroupEdge" as const,
              cursor: EXISTING_CARDGROUP.id,
              node: EXISTING_CARDGROUP,
            },
          ],
          pageInfo: {
            __typename: "PageInfo" as const,
            hasNextPage: false,
            hasPreviousPage: false,
            startCursor: EXISTING_CARDGROUP.id,
            endCursor: EXISTING_CARDGROUP.id,
          },
          totalCount: 1,
        },
      },
    });

    renderPage([makeCreateMock("Warm Cache Group")], cache);

    await user.type(screen.getByRole("textbox"), "Warm Cache Group");
    await user.click(screen.getByRole("button", { name: /create/i }));

    await waitFor(() => {
      expect(mockPush).toHaveBeenCalledWith(`/cardgroups/${CREATED_CARDGROUP.id}/edit`);
    });

    const result = cache.readQuery({
      query: MyCardgroupsConnectionDocument,
      variables: CARDGROUPS_DEFAULT_VARS,
    });
    expect(result?.myCardgroupsConnection.edges).toHaveLength(2);
    expect(result?.myCardgroupsConnection.edges[0]).toMatchObject({
      cursor: CREATED_CARDGROUP.id,
      node: { id: CREATED_CARDGROUP.id, name: "Warm Cache Group" },
    });
    expect(result?.myCardgroupsConnection.edges[1]).toMatchObject({
      cursor: EXISTING_CARDGROUP.id,
      node: { id: EXISTING_CARDGROUP.id },
    });
    expect(result?.myCardgroupsConnection.totalCount).toBe(2);
  });

  it("on success with returnTo navigates to returnTo?cardgroup=<id> and does not refresh", async () => {
    const user = userEvent.setup();

    renderPage([makeCreateMock("My New Group")], undefined, "/cards/new");

    await user.type(screen.getByRole("textbox"), "My New Group");
    await user.click(screen.getByRole("button", { name: /create/i }));

    await waitFor(() => {
      expect(mockPush).toHaveBeenCalledWith(`/cards/new?cardgroup=${CREATED_CARDGROUP.id}`);
    });
    expect(mockRefresh).not.toHaveBeenCalled();
  });

  it("on success with returnTo containing query string uses & separator", async () => {
    const user = userEvent.setup();

    renderPage([makeCreateMock("My New Group")], undefined, "/foo?bar=1");

    await user.type(screen.getByRole("textbox"), "My New Group");
    await user.click(screen.getByRole("button", { name: /create/i }));

    await waitFor(() => {
      expect(mockPush).toHaveBeenCalledWith(`/foo?bar=1&cardgroup=${CREATED_CARDGROUP.id}`);
    });
  });

  it("on success with null returnTo falls back to /cardgroups/<id>/edit", async () => {
    const user = userEvent.setup();

    renderPage([makeCreateMock("My New Group")], undefined, null);

    await user.type(screen.getByRole("textbox"), "My New Group");
    await user.click(screen.getByRole("button", { name: /create/i }));

    await waitFor(() => {
      expect(mockPush).toHaveBeenCalledWith(`/cardgroups/${CREATED_CARDGROUP.id}/edit`);
    });
  });
});

describe("authentication boundary", () => {
  beforeEach(() => {
    mockRedirect.mockClear();
  });

  it("redirects to /login when x-auth-status is anonymous", async () => {
    vi.mocked(headers).mockResolvedValueOnce(new Headers({ "x-auth-status": "anonymous" }));

    await expect(NewCardgroupPage({ searchParams: Promise.resolve({}) })).rejects.toThrow(
      "REDIRECT:/login",
    );

    expect(mockRedirect).toHaveBeenCalledWith("/login");
  });
});

describe("returnTo sanitisation at the page boundary", () => {
  it.each([
    ["/cards/new", "/cards/new"],
    ["/\t/evil.com", null],
    ["//evil.com", null],
    [["/a", "//evil.com"], null],
  ])("hands searchParams.returnTo %j to NewCardgroupClient as %j", async (raw, expected) => {
    const element = await NewCardgroupPage({
      searchParams: Promise.resolve({ returnTo: raw as unknown as string }),
    });

    expect(element.props.returnTo).toBe(expected);
  });
});
