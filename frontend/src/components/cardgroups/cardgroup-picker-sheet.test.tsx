// @vitest-environment happy-dom
// Use installApolloMockLeakSpy in every MockedProvider test to catch unexpected pagination requests.
import type { MockedResponse } from "@apollo/client/testing";
import { MockedProvider } from "@apollo/client/testing/react";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { NextIntlClientProvider } from "next-intl";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { MyCardgroupsConnectionDocument } from "@/generated/graphql";
import { PICKER_PAGE_SIZE } from "@/lib/pagination/page-size";
import {
  type ApolloMockLeakSpyResult,
  installApolloMockLeakSpy,
} from "../../../__tests__/utils/mock-apollo-paginated";
import enMessages from "../../../messages/en.json";
import CardgroupPickerSheet from "./cardgroup-picker-sheet";

vi.mock("next/link", () => ({
  default: ({ children, ...rest }: { children: React.ReactNode; [key: string]: unknown }) => (
    <a {...rest}>{children}</a>
  ),
}));

const CG_1 = {
  __typename: "Cardgroup" as const,
  id: "cg-1",
  name: "Spanish Vocab",
  updatedAt: "2026-01-01T00:00:00Z",
};
const CG_2 = {
  __typename: "Cardgroup" as const,
  id: "cg-2",
  name: "Japanese Kanji",
  updatedAt: "2026-01-02T00:00:00Z",
};
const CG_3 = {
  __typename: "Cardgroup" as const,
  id: "cg-3",
  name: "French Phrases",
  updatedAt: "2026-01-03T00:00:00Z",
};

function makeConnectionData(cardgroups: (typeof CG_1)[]) {
  return {
    myCardgroupsConnection: {
      __typename: "CardgroupConnection" as const,
      edges: cardgroups.map((cg) => ({
        __typename: "CardgroupEdge" as const,
        cursor: cg.id,
        node: cg,
      })),
      pageInfo: {
        __typename: "PageInfo" as const,
        hasNextPage: false,
        endCursor: cardgroups[cardgroups.length - 1]?.id ?? null,
      },
      totalCount: cardgroups.length,
    },
  };
}

function baseMocks(cardgroups: (typeof CG_1)[]): MockedResponse[] {
  return [
    {
      request: { query: MyCardgroupsConnectionDocument, variables: { first: PICKER_PAGE_SIZE } },
      result: { data: makeConnectionData(cardgroups) },
    },
  ];
}

type SheetProps = {
  open?: boolean;
  selectedId?: string | null;
  mocks?: MockedResponse[];
  createReturnTo?: string;
};

function renderSheet({
  open = true,
  selectedId = null,
  mocks = baseMocks([CG_1, CG_2]),
  createReturnTo = "/cards/new",
}: SheetProps = {}) {
  const onOpenChange = vi.fn();
  const onSelect = vi.fn();

  render(
    <NextIntlClientProvider locale="en" messages={enMessages} timeZone="UTC">
      <MockedProvider mocks={mocks}>
        <CardgroupPickerSheet
          open={open}
          onOpenChange={onOpenChange}
          selectedId={selectedId}
          onSelect={onSelect}
          createReturnTo={createReturnTo}
        />
      </MockedProvider>
    </NextIntlClientProvider>,
  );

  return { onOpenChange, onSelect };
}

let leakSpy: ApolloMockLeakSpyResult;

beforeEach(() => {
  leakSpy = installApolloMockLeakSpy({ operationNames: ["MyCardgroupsConnection"] });
});

afterEach(() => {
  leakSpy.assertNoLeaks();
  leakSpy.teardown();
});

describe("<CardgroupPickerSheet>", () => {
  it("does not fire the query when open=false", () => {
    renderSheet({ open: false, mocks: [] });
    // The leak spy catches any unexpected query because no responses are mocked.
    expect(screen.queryByText("Select cardgroup")).toBeNull();
  });

  it("shows a loading indicator while the query is in flight", async () => {
    renderSheet({
      mocks: [
        {
          request: {
            query: MyCardgroupsConnectionDocument,
            variables: { first: PICKER_PAGE_SIZE },
          },
          delay: Infinity,
          result: { data: makeConnectionData([]) },
        },
      ],
    });

    const loading = await screen.findByText(/loading/i);
    expect(loading).toBeInTheDocument();
  });

  it("shows error message and Retry button when the query fails", async () => {
    const errorMock: MockedResponse = {
      request: { query: MyCardgroupsConnectionDocument, variables: { first: PICKER_PAGE_SIZE } },
      error: new Error("network failure"),
    };

    renderSheet({ mocks: [errorMock] });

    expect(await screen.findByText(/failed to load cardgroups/i)).toBeInTheDocument();
    expect(screen.getByRole("button", { name: /retry/i })).toBeInTheDocument();
  });

  it("clicking Retry triggers a refetch and shows the cardgroup list on success", async () => {
    const user = userEvent.setup();

    const retryMocks: MockedResponse[] = [
      {
        request: { query: MyCardgroupsConnectionDocument, variables: { first: PICKER_PAGE_SIZE } },
        error: new Error("network failure"),
      },
      {
        request: { query: MyCardgroupsConnectionDocument, variables: { first: PICKER_PAGE_SIZE } },
        result: { data: makeConnectionData([CG_1, CG_2]) },
      },
    ];

    renderSheet({ mocks: retryMocks });

    expect(await screen.findByText(/failed to load cardgroups/i)).toBeInTheDocument();

    const retryButton = screen.getByRole("button", { name: /retry/i });

    await user.click(retryButton);

    expect(await screen.findByText("Spanish Vocab")).toBeInTheDocument();
    expect(screen.getByText("Japanese Kanji")).toBeInTheDocument();
  });

  it("S13: Retry that fails again warns once", async () => {
    const user = userEvent.setup();

    const doubleErrorMocks: MockedResponse[] = [
      {
        request: { query: MyCardgroupsConnectionDocument, variables: { first: PICKER_PAGE_SIZE } },
        error: new Error("network failure"),
      },
      {
        request: { query: MyCardgroupsConnectionDocument, variables: { first: PICKER_PAGE_SIZE } },
        error: new Error("still down"),
      },
    ];

    // Calls must flow through to the leak spy, and spies must be restored in LIFO order.
    const consoleWarnSpy = vi.spyOn(console, "warn");

    try {
      renderSheet({ mocks: doubleErrorMocks });

      expect(await screen.findByText(/failed to load cardgroups/i)).toBeInTheDocument();

      await user.click(screen.getByRole("button", { name: /retry/i }));

      await waitFor(() => {
        expect(consoleWarnSpy).toHaveBeenCalledWith(
          "[cardgroup-picker-sheet] refetch failed",
          expect.objectContaining({
            message: expect.any(String),
          }),
        );
      });

      expect(screen.getByText(/failed to load cardgroups/i)).toBeInTheDocument();
    } finally {
      consoleWarnSpy.mockRestore();
    }
  });

  it("renders all cardgroup names on successful load", async () => {
    renderSheet({ mocks: baseMocks([CG_1, CG_2, CG_3]) });

    expect(await screen.findByText("Spanish Vocab")).toBeInTheDocument();
    expect(screen.getByText("Japanese Kanji")).toBeInTheDocument();
    expect(screen.getByText("French Phrases")).toBeInTheDocument();
  });

  it("marks the selected cardgroup row as pressed", async () => {
    renderSheet({ mocks: baseMocks([CG_1, CG_2]), selectedId: "cg-1" });

    await screen.findByText("Spanish Vocab");

    const selectedBtn = screen.getByRole("button", { name: /spanish vocab/i });
    expect(selectedBtn).toHaveAttribute("aria-pressed", "true");

    const unselectedBtn = screen.getByRole("button", { name: /japanese kanji/i });
    expect(unselectedBtn).toHaveAttribute("aria-pressed", "false");
  });

  it("calls onSelect and closes the sheet when a row is clicked", async () => {
    const user = userEvent.setup();
    const { onSelect, onOpenChange } = renderSheet({
      mocks: baseMocks([CG_1, CG_2]),
      selectedId: "cg-1",
    });

    await screen.findByText("Japanese Kanji");

    await user.click(screen.getByRole("button", { name: /japanese kanji/i }));

    expect(onSelect).toHaveBeenCalledWith("cg-2");
    expect(onOpenChange).toHaveBeenCalledWith(false);
  });

  it("shows empty-state copy and the inline create link when the connection is empty", async () => {
    renderSheet({ mocks: baseMocks([]) });

    expect(await screen.findByText(/don't have any cardgroups yet/i)).toBeInTheDocument();

    expect(screen.getByRole("link", { name: /create new cardgroup/i })).toBeInTheDocument();
  });

  it("renders the 'Select cardgroup' sheet title when open", async () => {
    renderSheet({ mocks: baseMocks([CG_1]) });

    await waitFor(() => {
      expect(screen.getByText("Select cardgroup")).toBeInTheDocument();
    });
    expect(screen.getByText("Choose the cardgroup for this card.")).toBeInTheDocument();
  });

  it("shows the inline create link when the connection is non-empty", async () => {
    renderSheet({ mocks: baseMocks([CG_1, CG_2]) });

    await screen.findByText("Spanish Vocab");

    expect(screen.getByRole("link", { name: /create new cardgroup/i })).toBeInTheDocument();
  });

  it("builds the create link href with the encoded createReturnTo value", async () => {
    renderSheet({ mocks: baseMocks([CG_1]), createReturnTo: "/cards/new" });

    await screen.findByText("Spanish Vocab");

    const link = screen.getByRole("link", { name: /create new cardgroup/i });
    expect(link).toHaveAttribute(
      "href",
      `/cardgroups/new?returnTo=${encodeURIComponent("/cards/new")}`,
    );
    expect(link.getAttribute("href")).toContain("%2Fcards%2Fnew");
  });

  it("warns when myCardgroupsConnection arrives null from the server", async () => {
    const nullConnectionMock: MockedResponse = {
      request: { query: MyCardgroupsConnectionDocument, variables: { first: PICKER_PAGE_SIZE } },
      result: {
        data: {
          myCardgroupsConnection: null,
        },
      },
    };

    const consoleWarnSpy = vi.spyOn(console, "warn").mockImplementation(() => {});
    try {
      renderSheet({ mocks: [nullConnectionMock] });

      await waitFor(() => {
        expect(consoleWarnSpy).toHaveBeenCalledWith(
          expect.stringContaining("[cardgroup-picker-sheet]"),
        );
      });
    } finally {
      consoleWarnSpy.mockRestore();
    }
  });

  it("calls onOpenChange(false) when the inline create link is clicked", async () => {
    const user = userEvent.setup();
    const { onOpenChange } = renderSheet({ mocks: baseMocks([CG_1]) });

    await screen.findByText("Spanish Vocab");

    await user.click(screen.getByRole("link", { name: /create new cardgroup/i }));

    expect(onOpenChange).toHaveBeenCalledWith(false);
  });
});
