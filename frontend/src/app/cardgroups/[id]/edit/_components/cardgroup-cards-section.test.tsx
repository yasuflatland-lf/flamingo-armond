// @vitest-environment happy-dom

import type { MockedResponse } from "@apollo/client/testing";
import { MockedProvider } from "@apollo/client/testing/react";
import { act, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { ReactNode } from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { MasterCatalogDocument } from "@/generated/graphql";
import { renderWithIntl } from "@/test/render-with-intl";
import { CardgroupCardsSection } from "./cardgroup-cards-section";

const onAddCard = vi.fn();
const onBatchImport = vi.fn();

const BASE_CATALOG: MockedResponse = {
  request: {
    query: MasterCatalogDocument,
    variables: { first: 20, search: null },
  },
  maxUsageCount: Number.POSITIVE_INFINITY,
  result: {
    data: {
      masterCatalog: {
        __typename: "MasterCatalogConnection",
        totalCount: 1,
        edges: [
          {
            __typename: "MasterCatalogEdge",
            cursor: "cursor-master-1",
            node: {
              __typename: "MasterCardgroup",
              id: "master-1",
              name: "Business English",
              description: "Professional vocabulary",
              cardCount: 42,
            },
          },
        ],
        pageInfo: {
          __typename: "PageInfo",
          hasNextPage: false,
          endCursor: "cursor-master-1",
        },
      },
    },
  },
};

vi.mock("@/app/cardgroups/[id]/edit/cards/cards-client", () => ({
  CardsClient: ({
    sectionHeader,
  }: {
    sectionHeader: (args: {
      totalCount: number;
      onAddCard: () => void;
      onBatchImport: () => void;
    }) => ReactNode;
  }) => (
    <div data-testid="cards-client-stub">
      {sectionHeader({ totalCount: 12, onAddCard, onBatchImport })}
    </div>
  ),
}));

const PAGE_INFO = {
  __typename: "PageInfo" as const,
  hasNextPage: false,
  endCursor: null,
};

function renderSection(
  cardgroupId = "cg-1",
  totalCount = 7,
  renderPageHeader: (args: { totalCount: number }) => ReactNode = () => null,
  extraMocks: MockedResponse[] = [],
) {
  renderWithIntl(
    <MockedProvider mocks={[BASE_CATALOG, ...extraMocks]}>
      <CardgroupCardsSection
        cardgroupId={cardgroupId}
        cardgroupName="Test Cardgroup"
        initialConnection={{
          __typename: "CardConnection",
          edges: [],
          pageInfo: PAGE_INFO,
          totalCount,
        }}
        renderPageHeader={renderPageHeader}
      />
    </MockedProvider>,
  );
}

beforeEach(() => {
  onAddCard.mockClear();
  onBatchImport.mockClear();
});

describe("<CardgroupCardsSection>", () => {
  it("renders the toolbar buttons without a count chip", () => {
    renderSection("cg-1", 7);
    expect(screen.getByRole("link", { name: /start learning/i })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: /add card/i })).toBeInTheDocument();
    expect(screen.queryByRole("heading", { name: /cards \(/i })).not.toBeInTheDocument();
  });

  it("invokes renderPageHeader with the live totalCount from CardsClient", () => {
    renderSection("cg-1", 7, ({ totalCount }) => (
      <div data-testid="page-header-slot">{totalCount} cards</div>
    ));
    expect(screen.getByTestId("page-header-slot")).toHaveTextContent("12 cards");
  });

  it("renders a Start learning link to /learn/:id", () => {
    renderSection("cg-1");
    const link = screen.getByRole("link", { name: /start learning/i });
    expect(link).toHaveAttribute("href", "/learn/cg-1");
  });

  it("primary Add card button calls onAddCard", async () => {
    const user = userEvent.setup();
    renderSection("cg-1");
    await user.click(screen.getByRole("button", { name: /add card \+/i }));
    expect(onAddCard).toHaveBeenCalledTimes(1);
  });

  it("dropdown 'Add a card' item calls onAddCard", async () => {
    const user = userEvent.setup();
    renderSection("cg-1");
    await user.click(screen.getByRole("button", { name: /more add options/i }));
    const addItem = await screen.findByRole("menuitem", { name: /add a card/i });
    await user.click(addItem);
    expect(onAddCard).toHaveBeenCalledTimes(1);
  });

  it("dropdown 'Batch import' item calls onBatchImport", async () => {
    const user = userEvent.setup();
    renderSection("cg-1");
    await user.click(screen.getByRole("button", { name: /more add options/i }));
    const batchItem = await screen.findByRole("menuitem", { name: /batch import/i });
    await user.click(batchItem);
    expect(onBatchImport).toHaveBeenCalledTimes(1);
  });

  it("URL-encodes ampersand characters in the cardgroup id for the Start learning link", () => {
    renderSection("cg&evil");
    expect(screen.getByRole("link", { name: /start learning/i })).toHaveAttribute(
      "href",
      "/learn/cg%26evil",
    );
  });

  it("forwards the section header into the CardsClient sectionHeader slot", () => {
    renderSection();
    const stub = screen.getByTestId("cards-client-stub");
    expect(stub).toContainElement(screen.getByRole("link", { name: /start learning/i }));
    expect(stub).toContainElement(screen.getByRole("button", { name: /add card \+/i }));
  });

  it("opens the merge sheet when flamingo:merge fires for this cardgroup", async () => {
    renderSection("cg-1");
    act(() => {
      window.dispatchEvent(new CustomEvent("flamingo:merge", { detail: { ownerId: "cg-1" } }));
    });
    await waitFor(() => {
      expect(screen.getByTestId("merge-from-catalog-search")).toBeInTheDocument();
    });
  });

  it("ignores flamingo:merge for a different ownerId", () => {
    renderSection("cg-1");
    act(() => {
      window.dispatchEvent(new CustomEvent("flamingo:merge", { detail: { ownerId: "other" } }));
    });
    expect(screen.queryByTestId("merge-from-catalog-search")).not.toBeInTheDocument();
  });

  it("desktop split-button 'Merge from catalog' item opens the merge sheet", async () => {
    const user = userEvent.setup();
    renderSection("cg-1");
    await user.click(screen.getByRole("button", { name: /more add options/i }));
    const mergeItem = await screen.findByTestId("cardgroup-merge-menuitem");
    expect(mergeItem).toBeInTheDocument();
    await user.click(mergeItem);
    await waitFor(() => {
      expect(screen.getByTestId("merge-from-catalog-search")).toBeInTheDocument();
    });
  });
});
