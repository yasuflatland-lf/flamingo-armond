// @vitest-environment happy-dom
import { InMemoryCache } from "@apollo/client";
import { MockedProvider } from "@apollo/client/testing/react";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { GraphQLError } from "graphql";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

vi.mock("next/navigation", () => ({
  usePathname: () => "/cardgroups/cg-1/edit",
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
import { CardsByCardgroupConnectionDocument } from "@/generated/graphql";
import { UndoDeleteProvider } from "@/lib/undo-delete";
import enMessages from "../messages/en.json";

const CG_ID = "cg-1";
const PAGE_SIZE = 20;

type Card = {
  __typename: "Card";
  id: string;
  front: string;
  back: string;
  userCardState: {
    __typename: "UserCardState";
    due: string;
    state: number;
  };
  cardgroupId: string;
};

function makeCard(i: number): Card {
  return {
    __typename: "Card",
    id: `c-${i}`,
    front: `front-${i}`,
    back: `back-${i}`,
    userCardState: {
      __typename: "UserCardState",
      due: "2024-06-15",
      state: 0,
    },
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

function makeConnection(
  cards: Card[],
  hasNextPage: boolean,
): {
  __typename: "CardConnection";
  edges: ReturnType<typeof makeEdge>[];
  pageInfo: {
    __typename: "PageInfo";
    hasNextPage: boolean;
    hasPreviousPage: boolean;
    startCursor: string | null;
    endCursor: string | null;
  };
  totalCount: number;
} {
  return {
    __typename: "CardConnection",
    edges: cards.map(makeEdge),
    pageInfo: {
      __typename: "PageInfo",
      hasNextPage,
      hasPreviousPage: false,
      startCursor: cards[0]?.id ?? null,
      endCursor: cards[cards.length - 1]?.id ?? null,
    },
    totalCount: cards.length,
  };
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
  // Browsers stop callbacks after disconnect, so stale observers must not trigger fetchMore.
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
  vi.stubGlobal("IntersectionObserver", FakeIntersectionObserver);
});

afterEach(() => {
  vi.unstubAllGlobals();
});

describe("CardsClient pagination via IntersectionObserver", () => {
  it("retry on a second failure shows a fresh banner", async () => {
    const user = userEvent.setup();
    const firstBatch = Array.from({ length: 20 }, (_, i) => makeCard(i + 1));

    const initialConnection = {
      __typename: "CardConnection" as const,
      edges: firstBatch.map(makeEdge),
      pageInfo: {
        __typename: "PageInfo" as const,
        hasNextPage: true,
        hasPreviousPage: false,
        startCursor: "c-1",
        endCursor: "c-20",
      },
      totalCount: 40,
    };

    const mocks = [
      {
        request: {
          query: CardsByCardgroupConnectionDocument,
          variables: { cardgroupId: CG_ID, first: PAGE_SIZE, search: null },
        },
        result: {
          data: { cardsByCardgroupConnection: makeConnection(firstBatch, true) },
        },
      },
      {
        request: {
          query: CardsByCardgroupConnectionDocument,
          variables: {
            cardgroupId: CG_ID,
            first: PAGE_SIZE,
            after: "c-20",
            search: null,
            withTotalCount: false,
          },
        },
        result: {
          errors: [new GraphQLError("boom1", { extensions: { code: "INTERNAL" } })],
        },
      },
      {
        request: {
          query: CardsByCardgroupConnectionDocument,
          variables: {
            cardgroupId: CG_ID,
            first: PAGE_SIZE,
            after: "c-20",
            search: null,
            withTotalCount: false,
          },
        },
        result: {
          errors: [new GraphQLError("boom2", { extensions: { code: "CANCELLED" } })],
        },
      },
    ];

    const cache = new InMemoryCache();
    cache.writeQuery({
      query: CardsByCardgroupConnectionDocument,
      variables: { cardgroupId: CG_ID, first: PAGE_SIZE, search: null },
      data: { cardsByCardgroupConnection: makeConnection(firstBatch, true) },
    });

    render(
      <MockedProvider mocks={mocks as never} cache={cache}>
        <NextIntlClientProvider locale="en" messages={enMessages} timeZone="UTC">
          <UndoDeleteProvider>
            <CardsClient
              cardgroupId={CG_ID}
              cardgroupName="Test Cardgroup"
              initialConnection={initialConnection}
              sectionHeader={({ totalCount }) => <h2>Cards ({totalCount})</h2>}
            />
          </UndoDeleteProvider>
        </NextIntlClientProvider>
      </MockedProvider>,
    );

    fireIntersect();
    const banner1 = await screen.findByTestId("cards-fetch-more-error");
    expect(banner1).toHaveTextContent(enMessages.Errors.internal);

    await user.click(screen.getByRole("button", { name: /retry/i }));

    await waitFor(() => {
      expect(screen.getByTestId("cards-fetch-more-error")).toHaveTextContent(
        enMessages.Errors.cancelled,
      );
    });
  });
});
