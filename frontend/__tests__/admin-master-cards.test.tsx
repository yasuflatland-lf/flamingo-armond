// @vitest-environment happy-dom

vi.mock("next/navigation", () => ({
  redirect: vi.fn((url: string) => {
    throw new Error(`REDIRECT:${url}`);
  }),
  notFound: vi.fn(() => {
    throw new Error("NOT_FOUND");
  }),
  useRouter: () => ({ push: vi.fn(), refresh: vi.fn() }),
  usePathname: () => "/admin/masters/m-broad-1/edit",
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
// Avoid loading the gesture library.
vi.mock("@/components/cardgroups/swipeable-row", async () => {
  const { forwardRef } = await import("react");
  return {
    SwipeableRow: forwardRef(function Mock(
      { children }: { children: React.ReactNode },
      _ref: React.Ref<{ close(): void }>,
    ) {
      return <div>{children}</div>;
    }),
  };
});

import { MockedProvider } from "@apollo/client/testing/react";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { NextIntlClientProvider } from "next-intl";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { masterCardsDefaultVars } from "@/app/admin/masters/[id]/edit/cards/queries";
import { MasterManagementClient } from "@/app/admin/masters/[id]/edit/master-management-client";
import {
  AdminCreateMasterCardDocument,
  AdminMasterCardsConnectionDocument,
} from "@/generated/graphql";
import { UndoDeleteProvider } from "@/lib/undo-delete";
import enMessages from "../messages/en.json";

const ID = "m-broad-1";
const C1 = "c-broad-1";

const DECK = {
  __typename: "MasterCardgroup" as const,
  id: ID,
  name: "Broad Test Deck",
  description: null,
  status: "DRAFT" as const,
  isDefaultStarter: false,
  sortOrder: 0,
  cardCount: 1,
};

const INITIAL_EDGE = {
  __typename: "MasterCardEdge" as const,
  cursor: C1,
  node: {
    __typename: "MasterCard" as const,
    id: C1,
    front: "apple",
    back: "apple-back",
  },
};

const INITIAL_PAGE_INFO = {
  __typename: "PageInfo" as const,
  hasNextPage: false,
  endCursor: C1,
};

// Background refetches would otherwise trigger unmatched mock warnings.
const connMock = {
  request: {
    query: AdminMasterCardsConnectionDocument,
    variables: masterCardsDefaultVars(ID),
  },
  result: {
    data: {
      adminMasterCardsConnection: {
        __typename: "MasterCardConnection",
        edges: [INITIAL_EDGE],
        pageInfo: INITIAL_PAGE_INFO,
        totalCount: 1,
      },
    },
  },
};

class FakeIO {
  observe() {}
  unobserve() {}
  disconnect() {}
  takeRecords(): IntersectionObserverEntry[] {
    return [];
  }
}

beforeEach(() => {
  vi.stubGlobal("IntersectionObserver", FakeIO);
});
afterEach(() => {
  vi.unstubAllGlobals();
  vi.clearAllMocks();
});

function renderClient(mocks: object[] = [connMock]) {
  render(
    <MockedProvider mocks={mocks as never}>
      <NextIntlClientProvider locale="en" messages={enMessages} timeZone="UTC">
        <UndoDeleteProvider>
          <MasterManagementClient
            master={DECK}
            initialConnection={{
              __typename: "MasterCardConnection",
              edges: [INITIAL_EDGE],
              pageInfo: INITIAL_PAGE_INFO,
              totalCount: 1,
            }}
          />
        </UndoDeleteProvider>
      </NextIntlClientProvider>
    </MockedProvider>,
  );
}

describe("MasterManagementClient — broad page integration", () => {
  it("renders the seeded card and shows the initial card count in the header", async () => {
    renderClient();

    expect(screen.getByText("apple")).toBeInTheDocument();

    await waitFor(() => {
      expect(screen.getAllByText("1 card")).toHaveLength(1);
    });
  });

  it("updates the header count from 1 to 2 after a successful card create", async () => {
    const user = userEvent.setup();
    const C2 = "c-broad-2";

    const createMock = {
      request: {
        query: AdminCreateMasterCardDocument,
        variables: {
          input: {
            masterCardgroupId: ID,
            front: "banana",
            back: "banana-back",
          },
        },
      },
      result: {
        data: {
          adminCreateMasterCard: {
            __typename: "CreateMasterCardSuccess",
            masterCard: {
              __typename: "MasterCard",
              id: C2,
              front: "banana",
              back: "banana-back",
            },
          },
        },
      },
    };

    renderClient([connMock, createMock]);

    await waitFor(() => {
      expect(screen.getAllByText("1 card")).toHaveLength(1);
    });

    await user.click(screen.getByRole("button", { name: /add card/i }));

    const frontInput = await screen.findByLabelText(/front/i);
    const backInput = screen.getByLabelText(/back/i);

    await user.type(frontInput, "banana");
    await user.type(backInput, "banana-back");

    await user.click(screen.getByRole("button", { name: /^add$/i }));

    await waitFor(() => {
      expect(screen.getAllByText("2 cards")).toHaveLength(1);
    });
  });
});
