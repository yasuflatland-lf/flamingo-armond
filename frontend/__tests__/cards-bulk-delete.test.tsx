// @vitest-environment happy-dom
import { InMemoryCache } from "@apollo/client";
import { MockedProvider } from "@apollo/client/testing/react";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { GraphQLError } from "graphql";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

vi.mock("next/navigation", () => ({
  usePathname: () => "/cardgroups/cg-bulk-1/edit",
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

import { NextIntlClientProvider } from "next-intl";
import { CardsClient } from "@/app/cardgroups/[id]/edit/cards/cards-client";
import { CardsByCardgroupConnectionDocument, DeleteCardsDocument } from "@/generated/graphql";
import { UndoDeleteProvider } from "@/lib/undo-delete";
import enMessages from "../messages/en.json";

const CG_ID = "cg-bulk-1";
const PAGE_SIZE = 20;

type Card = {
  __typename: "Card";
  id: string;
  front: string;
  back: string;
  cardgroupId: string;
};

function makeCard(i: number): Card {
  return {
    __typename: "Card",
    id: `c-${i}`,
    front: `front-${i}`,
    back: `back-${i}`,
    cardgroupId: CG_ID,
  };
}

function makeEdge(card: Card) {
  return {
    __typename: "CardEdge" as const,
    cursor: card.id,
    node: card,
  };
}

function makeConnection(cards: Card[], hasNextPage = false) {
  return {
    __typename: "CardConnection" as const,
    edges: cards.map(makeEdge),
    pageInfo: {
      __typename: "PageInfo" as const,
      hasNextPage,
      endCursor: cards[cards.length - 1]?.id ?? null,
    },
    totalCount: cards.length,
  };
}

// The pagination hooks would otherwise interfere with bulk deletion.
class FakeIntersectionObserver {
  observe() {}
  unobserve() {}
  disconnect() {}
  takeRecords(): IntersectionObserverEntry[] {
    return [];
  }
}

beforeEach(() => {
  vi.stubGlobal("IntersectionObserver", FakeIntersectionObserver);
});

afterEach(() => {
  vi.unstubAllGlobals();
});

function renderCardsClient(cards: Card[], mocks: object[]) {
  const connection = makeConnection(cards);
  const cache = new InMemoryCache();
  cache.writeQuery({
    query: CardsByCardgroupConnectionDocument,
    // Omitting search: null creates a separate cache key, so the bulk-delete readQuery misses.
    variables: { cardgroupId: CG_ID, first: PAGE_SIZE, search: null },
    data: { cardsByCardgroupConnection: connection },
  });

  render(
    <MockedProvider mocks={mocks as never} cache={cache}>
      <NextIntlClientProvider locale="en" messages={enMessages} timeZone="UTC">
        <UndoDeleteProvider>
          <CardsClient
            cardgroupId={CG_ID}
            cardgroupName="Test Cardgroup"
            initialConnection={connection}
            sectionHeader={({ totalCount }) => <h2>Cards ({totalCount})</h2>}
          />
        </UndoDeleteProvider>
      </NextIntlClientProvider>
    </MockedProvider>,
  );
}

describe("CardsClient — bulk delete", () => {
  it("does not show the bulk action bar on initial render", () => {
    const cards = [makeCard(1), makeCard(2), makeCard(3)];
    renderCardsClient(cards, []);

    expect(screen.queryByTestId("cards-bulk-action-bar")).not.toBeInTheDocument();
  });

  it("shows the bulk action bar with correct count after selecting two cards", async () => {
    const user = userEvent.setup();
    const cards = [makeCard(1), makeCard(2), makeCard(3)];
    renderCardsClient(cards, []);

    const cb1 = screen.getByTestId("card-select-c-1");
    const cb2 = screen.getByTestId("card-select-c-2");

    await user.click(cb1);
    await user.click(cb2);

    const bar = screen.getByTestId("cards-bulk-action-bar");
    expect(bar).toBeInTheDocument();
    expect(bar).toHaveTextContent("2 selected");
  });

  it("opens the confirmation dialog when Delete selected is clicked", async () => {
    const user = userEvent.setup();
    const cards = [makeCard(1), makeCard(2)];
    renderCardsClient(cards, []);

    await user.click(screen.getByTestId("card-select-c-1"));
    await user.click(screen.getByTestId("card-select-c-2"));

    await user.click(screen.getByTestId("cards-bulk-delete-button"));

    expect(await screen.findByRole("alertdialog")).toBeInTheDocument();
    expect(screen.getByText("Delete 2 cards?")).toBeInTheDocument();
    expect(screen.getByText("This action cannot be undone.")).toBeInTheDocument();
  });

  it("renders the bulk-delete trigger as a ghost while the confirm stays filled", async () => {
    const user = userEvent.setup();
    const cards = [makeCard(1), makeCard(2)];
    renderCardsClient(cards, []);

    await user.click(screen.getByTestId("card-select-c-1"));
    await user.click(screen.getByTestId("card-select-c-2"));

    const trigger = screen.getByTestId("cards-bulk-delete-button");
    expect(trigger).not.toHaveClass("bg-destructive");
    expect(trigger).toHaveClass("text-destructive");

    await user.click(trigger);
    await screen.findByRole("alertdialog");
    expect(screen.getByTestId("cards-bulk-confirm")).toHaveClass("bg-destructive");
  });

  it("fires the mutation on confirm; rows disappear and totalCount decrements", async () => {
    const user = userEvent.setup();
    const cards = [makeCard(1), makeCard(2), makeCard(3)];

    let mutationCalled = false;
    const mocks = [
      {
        request: {
          query: DeleteCardsDocument,
          variables: { ids: ["c-1", "c-2"] },
        },
        result: () => {
          mutationCalled = true;
          return { data: { deleteCards: 2 } };
        },
      },
    ];

    renderCardsClient(cards, mocks);

    await user.click(screen.getByTestId("card-select-c-1"));
    await user.click(screen.getByTestId("card-select-c-2"));

    await user.click(screen.getByTestId("cards-bulk-delete-button"));
    await screen.findByRole("alertdialog");

    await user.click(screen.getByTestId("cards-bulk-confirm"));

    await waitFor(() => {
      expect(mutationCalled).toBe(true);
    });

    await waitFor(() => {
      expect(screen.queryByText("front-1")).not.toBeInTheDocument();
      expect(screen.queryByText("front-2")).not.toBeInTheDocument();
    });

    expect(screen.getByText("front-3")).toBeInTheDocument();

    expect(screen.getByText("Cards (1)")).toBeInTheDocument();

    expect(screen.queryByTestId("cards-bulk-action-bar")).not.toBeInTheDocument();
  });

  it("clears selection when the Cancel button in the action bar is clicked", async () => {
    const user = userEvent.setup();
    const cards = [makeCard(1), makeCard(2)];

    // An unexpected mutation triggers a warning without a matching mock.
    renderCardsClient(cards, []);

    await user.click(screen.getByTestId("card-select-c-1"));
    await user.click(screen.getByTestId("card-select-c-2"));
    expect(screen.getByTestId("cards-bulk-action-bar")).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: /^cancel$/i }));

    expect(screen.queryByTestId("cards-bulk-action-bar")).not.toBeInTheDocument();
  });

  it("leaves cards and count unchanged when backend returns deleteCards 0", async () => {
    const user = userEvent.setup();
    const cards = [makeCard(1), makeCard(2), makeCard(3)];

    const evictSpy = vi.fn();
    const cache = new InMemoryCache();
    cache.evict = evictSpy;
    const connection = makeConnection(cards);
    cache.writeQuery({
      query: CardsByCardgroupConnectionDocument,
      variables: { cardgroupId: CG_ID, first: PAGE_SIZE },
      data: { cardsByCardgroupConnection: connection },
    });

    const mocks = [
      {
        request: {
          query: DeleteCardsDocument,
          variables: { ids: ["c-1", "c-2"] },
        },
        result: { data: { deleteCards: 0 } },
      },
    ];

    render(
      <MockedProvider mocks={mocks as never} cache={cache}>
        <NextIntlClientProvider locale="en" messages={enMessages} timeZone="UTC">
          <UndoDeleteProvider>
            <CardsClient
              cardgroupId={CG_ID}
              cardgroupName="Test Cardgroup"
              initialConnection={connection}
              sectionHeader={({ totalCount }) => <h2>Cards ({totalCount})</h2>}
            />
          </UndoDeleteProvider>
        </NextIntlClientProvider>
      </MockedProvider>,
    );

    await user.click(screen.getByTestId("card-select-c-1"));
    await user.click(screen.getByTestId("card-select-c-2"));
    await user.click(screen.getByTestId("cards-bulk-delete-button"));
    await screen.findByRole("alertdialog");
    await user.click(screen.getByTestId("cards-bulk-confirm"));

    await waitFor(() => {
      expect(screen.queryByTestId("cards-bulk-action-bar")).not.toBeInTheDocument();
    });

    expect(screen.getByText("Cards (3)")).toBeInTheDocument();
    expect(screen.getByText("front-1")).toBeInTheDocument();
    expect(screen.getByText("front-2")).toBeInTheDocument();
    expect(screen.getByText("front-3")).toBeInTheDocument();

    expect(screen.queryByTestId("cards-bulk-delete-error")).not.toBeInTheDocument();

    expect(evictSpy).not.toHaveBeenCalled();
  });

  it("shows error banner on mutation failure and preserves the selection", async () => {
    const user = userEvent.setup();
    const cards = [makeCard(1), makeCard(2)];

    const mocks = [
      {
        request: {
          query: DeleteCardsDocument,
          variables: { ids: ["c-1", "c-2"] },
        },
        result: {
          errors: [new GraphQLError("permission denied", { extensions: { code: "FORBIDDEN" } })],
        },
      },
    ];

    renderCardsClient(cards, mocks);

    await user.click(screen.getByTestId("card-select-c-1"));
    await user.click(screen.getByTestId("card-select-c-2"));

    await user.click(screen.getByTestId("cards-bulk-delete-button"));
    await screen.findByRole("alertdialog");
    await user.click(screen.getByTestId("cards-bulk-confirm"));

    const banner = await screen.findByTestId("cards-bulk-delete-error");
    expect(banner).toBeInTheDocument();

    await waitFor(() => {
      expect(screen.getByTestId("cards-bulk-action-bar")).toHaveTextContent("2 selected");
    });

    expect(screen.getByText("front-1")).toBeInTheDocument();
    expect(screen.getByText("front-2")).toBeInTheDocument();
  });
});
