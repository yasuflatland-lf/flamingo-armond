// @vitest-environment happy-dom
import { InMemoryCache } from "@apollo/client";
import { MockedProvider } from "@apollo/client/testing/react";
import { act, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import {
  AdminCreateMasterCardDocument,
  AdminMasterCardsConnectionDocument,
  AdminUpdateMasterCardDocument,
} from "@/generated/graphql";
import { UndoDeleteProvider } from "@/lib/undo-delete";
import { renderWithIntl } from "@/test/render-with-intl";
import jaMessages from "../../../../../../../messages/ja.json";
import { MasterCardsClient } from "./master-cards-client";
import { masterCardsDefaultVars } from "./queries";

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

const MASTER_ID = "m-1";
const edge = (id: string, front: string) => ({
  __typename: "MasterCardEdge" as const,
  cursor: id,
  node: {
    __typename: "MasterCard" as const,
    id,
    front,
    back: `${front}-back`,
  },
});

const seed = {
  request: {
    query: AdminMasterCardsConnectionDocument,
    variables: masterCardsDefaultVars(MASTER_ID),
  },
  result: {
    data: {
      adminMasterCardsConnection: {
        __typename: "MasterCardConnection" as const,
        edges: [edge("c-1", "apple")],
        pageInfo: {
          __typename: "PageInfo" as const,
          hasNextPage: false,
          endCursor: "c-1",
        },
        totalCount: 1,
      },
    },
  },
};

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

beforeEach(() => {
  ioCallbacks = [];
  vi.stubGlobal("IntersectionObserver", FakeIntersectionObserver);
});

afterEach(() => {
  vi.unstubAllGlobals();
});

function renderClient(
  sectionHeader: React.ComponentProps<typeof MasterCardsClient>["sectionHeader"] = ({
    totalCount,
  }) => <h2>Cards ({totalCount})</h2>,
  extraMocks: object[] = [],
  cache?: InMemoryCache,
) {
  return renderWithIntl(
    <MockedProvider cache={cache} mocks={[seed, ...extraMocks] as never}>
      <UndoDeleteProvider>
        <MasterCardsClient
          masterId={MASTER_ID}
          deckName="Deck One"
          initialConnection={{
            __typename: "MasterCardConnection",
            edges: [edge("c-1", "apple")],
            pageInfo: seed.result.data.adminMasterCardsConnection.pageInfo,
            totalCount: 1,
          }}
          sectionHeader={sectionHeader}
        />
      </UndoDeleteProvider>
    </MockedProvider>,
  );
}

describe("<MasterCardsClient>", () => {
  it("a card added before a remount survives a stale server page", () => {
    const cache = new InMemoryCache();
    const first = renderClient(undefined, [], cache);
    const page = seed.result.data.adminMasterCardsConnection;
    cache.writeQuery({
      ...seed.request,
      data: {
        adminMasterCardsConnection: {
          ...page,
          edges: [...page.edges, edge("c-2", "pear")],
          totalCount: 2,
        },
      },
    });
    first.unmount();

    renderClient(undefined, [], cache);
    expect(screen.getByText("pear")).toBeInTheDocument();
  });

  it("renders the seeded card and passes the live total count to the section header", async () => {
    renderClient(({ totalCount }) => <span data-testid="hdr-count">{totalCount}</span>);
    expect(screen.getByText("apple")).toBeInTheDocument();
    await waitFor(() => expect(screen.getByTestId("hdr-count")).toHaveTextContent("1"));
  });

  it("opens the add-card sheet when a flamingo:add-master-card event targets this master", async () => {
    renderClient();
    act(() => {
      window.dispatchEvent(
        new CustomEvent("flamingo:add-master-card", { detail: { masterId: MASTER_ID } }),
      );
    });
    expect(await screen.findByLabelText(/front/i)).toBeInTheDocument();
  });

  it("ignores a flamingo:add-master-card event addressed to a different master", async () => {
    renderClient();
    act(() => {
      window.dispatchEvent(
        new CustomEvent("flamingo:add-master-card", { detail: { masterId: "other-master" } }),
      );
    });
    expect(screen.getByText("apple")).toBeInTheDocument();
    expect(screen.queryByLabelText(/front/i)).not.toBeInTheDocument();
  });

  it("opens the add-card sheet via the section-header onAddCard callback", async () => {
    renderClient(({ onAddCard }) => (
      <button type="button" data-testid="hdr-add" onClick={onAddCard}>
        add
      </button>
    ));
    await userEvent.click(screen.getByTestId("hdr-add"));
    expect(screen.getByLabelText(/front/i)).toBeInTheDocument();
  });

  it("opens the batch-import sheet via the section-header onBatchImport callback", async () => {
    renderClient(({ onBatchImport }) => (
      <button type="button" data-testid="hdr-import" onClick={onBatchImport}>
        import
      </button>
    ));
    await userEvent.click(screen.getByTestId("hdr-import"));
    expect(await screen.findByTestId("batch-import-payload")).toBeInTheDocument();
  });

  it("opens the batch-import sheet when flamingo:batch-import fires for this master", async () => {
    renderClient();
    act(() => {
      window.dispatchEvent(
        new CustomEvent("flamingo:batch-import", { detail: { ownerId: MASTER_ID } }),
      );
    });
    expect(await screen.findByTestId("batch-import-payload")).toBeInTheDocument();
  });

  it("ignores flamingo:batch-import for a different ownerId", () => {
    renderClient();
    act(() => {
      window.dispatchEvent(
        new CustomEvent("flamingo:batch-import", { detail: { ownerId: "other" } }),
      );
    });
    expect(screen.queryByTestId("batch-import-payload")).not.toBeInTheDocument();
  });

  it("keeps the add sheet open after creating, shows the added count, clears the fields", async () => {
    const createMock = {
      request: {
        query: AdminCreateMasterCardDocument,
        variables: { input: { masterCardgroupId: MASTER_ID, front: "hello", back: "world" } },
      },
      result: {
        data: {
          adminCreateMasterCard: {
            __typename: "CreateMasterCardSuccess" as const,
            masterCard: {
              __typename: "MasterCard" as const,
              id: "new-1",
              front: "hello",
              back: "world",
            },
          },
        },
      },
    };

    const user = userEvent.setup();
    renderClient(undefined, [createMock]);
    act(() => {
      window.dispatchEvent(
        new CustomEvent("flamingo:add-master-card", { detail: { masterId: MASTER_ID } }),
      );
    });
    const sheet = await screen.findByRole("dialog");
    await user.type(within(sheet).getByLabelText(/front/i), "hello");
    await user.type(within(sheet).getByLabelText(/back/i), "world");
    await user.click(within(sheet).getByRole("button", { name: /^add$/i }));

    expect(await within(sheet).findByText(/1 added/i)).toBeInTheDocument();
    expect(within(sheet).getByLabelText(/front/i)).toHaveValue("");
  });

  it("renders the localized fetchMore-failure banner under the ja locale", async () => {
    const pageInfoWithNext = {
      __typename: "PageInfo" as const,
      hasNextPage: true,
      endCursor: "c-1",
    };
    const seedWithNext = {
      request: {
        query: AdminMasterCardsConnectionDocument,
        variables: masterCardsDefaultVars(MASTER_ID),
      },
      result: {
        data: {
          adminMasterCardsConnection: {
            __typename: "MasterCardConnection" as const,
            edges: [edge("c-1", "apple")],
            pageInfo: pageInfoWithNext,
            totalCount: 1,
          },
        },
      },
    };
    // A network error would bypass the localized fallback (#535).
    const { CombinedGraphQLErrors } = await import("@apollo/client/errors");
    const fieldOnlyError = new CombinedGraphQLErrors({
      data: null,
      errors: [{ message: "bad input", extensions: { code: "BAD_USER_INPUT", field: "search" } }],
    });
    const fetchMoreErrorMock = {
      request: {
        query: AdminMasterCardsConnectionDocument,
        variables: {
          ...masterCardsDefaultVars(MASTER_ID),
          after: "c-1",
          search: null,
          withTotalCount: false,
        },
      },
      error: fieldOnlyError,
    };

    renderWithIntl(
      <MockedProvider mocks={[seedWithNext, fetchMoreErrorMock]}>
        <UndoDeleteProvider>
          <MasterCardsClient
            masterId={MASTER_ID}
            deckName="Deck One"
            initialConnection={{
              __typename: "MasterCardConnection",
              edges: [edge("c-1", "apple")],
              pageInfo: pageInfoWithNext,
              totalCount: 1,
            }}
            sectionHeader={({ totalCount }) => <h2>Cards ({totalCount})</h2>}
          />
        </UndoDeleteProvider>
      </MockedProvider>,
      { locale: "ja", messages: jaMessages },
    );

    fireIntersect();

    const banner = await screen.findByTestId("cards-fetch-more-error");
    // The language policy keeps CJK literals out of source.
    expect(banner).toHaveTextContent(jaMessages.Cards.fetchMoreFailed);
    expect(banner).not.toHaveTextContent("Could not load more cards");
  });
});

async function submitDuplicate(delay = 0) {
  const existing = edge("c-1", "apple").node;
  renderClient(
    ({ onAddCard }) => (
      <button type="button" onClick={onAddCard}>
        Add card
      </button>
    ),
    [
      {
        request: {
          query: AdminCreateMasterCardDocument,
          variables: {
            input: { masterCardgroupId: MASTER_ID, front: "Apple", back: "New answer" },
          },
        },
        result: {
          data: {
            adminCreateMasterCard: {
              __typename: "MasterCardDuplicateFrontError",
              message: "Already exists",
              existingCardId: existing.id,
              existingBack: existing.back,
            },
          },
        },
      },
      {
        delay,
        request: {
          query: AdminUpdateMasterCardDocument,
          variables: { id: existing.id, input: { back: "New answer" } },
        },
        result: {
          data: {
            adminUpdateMasterCard: {
              __typename: "UpdateMasterCardSuccess",
              masterCard: { ...existing, back: "New answer" },
            },
          },
        },
      },
    ],
  );

  const user = userEvent.setup();
  await user.click(screen.getByRole("button", { name: "Add card" }));
  await user.type(screen.getByRole("textbox", { name: /front/i }), "Apple");
  await user.type(screen.getByRole("textbox", { name: /back/i }), "New answer");
  await user.click(screen.getByRole("button", { name: "Add" }));
  expect(await screen.findByRole("alertdialog")).toHaveTextContent(existing.back);
  return user;
}

describe("<MasterCardsClient> duplicate overwrite", () => {
  it("updates only the existing back and clears the form while leaving the sheet open", async () => {
    const user = await submitDuplicate();

    await user.click(screen.getByRole("button", { name: "Overwrite" }));

    await waitFor(() => {
      expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument();
      expect(screen.getByRole("textbox", { name: /front/i })).toHaveValue("");
      expect(screen.getByRole("textbox", { name: /back/i })).toHaveValue("");
    });
    expect(screen.getByRole("heading", { name: "Add card" })).toBeInTheDocument();
    expect(screen.getByText("apple")).toBeInTheDocument();
    expect(screen.getByText("New answer")).toBeInTheDocument();
  });

  it("disables confirmation while the update is pending", async () => {
    const user = await submitDuplicate(Infinity);

    await user.click(screen.getByRole("button", { name: "Overwrite" }));

    expect(await screen.findByRole("button", { name: "Overwriting…" })).toBeDisabled();
    expect(screen.getByRole("alertdialog")).toBeInTheDocument();
  });
});
