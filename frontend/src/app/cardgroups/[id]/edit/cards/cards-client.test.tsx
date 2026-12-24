// @vitest-environment happy-dom
import { InMemoryCache } from "@apollo/client";
import { MockedProvider } from "@apollo/client/testing/react";
import { act, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { GraphQLError } from "graphql";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import {
  CardsByCardgroupConnectionDocument,
  CreateCardDocument,
  DeleteCardDocument,
  DeleteCardsDocument,
  UpdateCardDocument,
} from "@/generated/graphql";
import { UndoDeleteProvider } from "@/lib/undo-delete";
import { renderWithIntl } from "@/test/render-with-intl";
import {
  type ApolloMockLeakSpyResult,
  installApolloMockLeakSpy,
} from "../../../../../../__tests__/utils/mock-apollo-paginated";
import enMessages from "../../../../../../messages/en.json";
import jaMessages from "../../../../../../messages/ja.json";

let lastUndoAction: (() => void) | undefined;
vi.mock("sonner", () => ({
  toast: vi.fn((_label: string, opts?: { action?: { onClick?: () => void } }) => {
    lastUndoAction = opts?.action?.onClick;
  }),
}));

const mockUsePathname = vi.fn(() => "/cardgroups/cg-1/edit");
vi.mock("next/navigation", () => ({
  usePathname: () => mockUsePathname(),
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

// Simulating pointer events for a half-swipe is unreliable.
vi.mock("@/components/cardgroups/swipeable-row", async () => {
  const { forwardRef } = await import("react");
  return {
    SwipeableRow: forwardRef(function SwipeableRowMock(
      {
        children,
        disabled,
        onDelete: _onDelete,
        ariaLabel: _ariaLabel,
      }: {
        children: React.ReactNode;
        disabled?: boolean;
        onDelete: () => void;
        ariaLabel: string | null;
      },
      _ref: React.Ref<{ close(): void }>,
    ) {
      return (
        <div data-testid="swipeable-row-mock" data-disabled={disabled ? "true" : "false"}>
          {children}
        </div>
      );
    }),
  };
});

import { CardsClient } from "./cards-client";

const CG_ID = "cg-1";
const PAGE_SIZE = 20;

const userCardState = (due: string, state: number) => ({
  __typename: "UserCardState" as const,
  due,
  state,
});

const CARD_1 = {
  __typename: "Card" as const,
  id: "c-1",
  front: "Hello",
  back: "Hola",
  userCardState: userCardState("2024-06-15", 0),
  cardgroupId: CG_ID,
};

const CARD_2 = {
  __typename: "Card" as const,
  id: "c-2",
  front: "Bye",
  back: "Adios",
  userCardState: userCardState("2024-06-15", 0),
  cardgroupId: CG_ID,
};

const CARD_3 = {
  ...CARD_1,
  id: "c-3",
  front: "Thanks",
  back: "Gracias",
};

function edge(card: typeof CARD_1) {
  return {
    __typename: "CardEdge" as const,
    cursor: card.id,
    node: card,
  };
}

function connection(
  cards: ReadonlyArray<typeof CARD_1>,
  hasNext = false,
): {
  __typename: "CardConnection";
  edges: ReturnType<typeof edge>[];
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
    __typename: "CardConnection" as const,
    edges: cards.map(edge),
    pageInfo: {
      __typename: "PageInfo" as const,
      hasNextPage: hasNext,
      hasPreviousPage: false,
      startCursor: cards[0]?.id ?? null,
      endCursor: cards[cards.length - 1]?.id ?? null,
    },
    totalCount: cards.length,
  };
}

const DEFAULT_VARS = { cardgroupId: CG_ID, first: PAGE_SIZE, search: null };

function makeUpdateMock(id: string, input: { front: string; back: string }, card = CARD_1) {
  return {
    request: { query: UpdateCardDocument, variables: { id, input } },
    result: {
      data: {
        updateCard: { __typename: "UpdateCardSuccess" as const, card },
      },
    },
  };
}

function makeCreateMock(args: {
  front: string;
  back: string;
  cardId?: string;
  duplicateMessage?: string;
  errors?: GraphQLError[];
}) {
  const { front, back, cardId = "c-new", duplicateMessage, errors } = args;
  return {
    request: {
      query: CreateCardDocument,
      variables: { input: { cardgroupId: CG_ID, front, back } },
    },
    result: () => {
      if (errors) return { errors };
      if (duplicateMessage) {
        return {
          data: {
            createCard: {
              __typename: "CardDuplicateFrontError" as const,
              message: duplicateMessage,
              existingCardId: "c-existing",
              existingBack: "Existing back",
            },
          },
        };
      }
      return {
        data: {
          createCard: {
            __typename: "CreateCardSuccess" as const,
            card: {
              __typename: "Card" as const,
              id: cardId,
              front,
              back,
              userCardState: userCardState("2026-05-23T00:00:00Z", 0),
              cardgroupId: CG_ID,
            },
          },
        },
      };
    },
  };
}

function renderClient(
  mocks: unknown[],
  initialCards: (typeof CARD_1)[] | null = [CARD_1, CARD_2],
  options: {
    cache?: InMemoryCache;
    sectionHeader?: React.ComponentProps<typeof CardsClient>["sectionHeader"];
  } = {},
) {
  const initialConn = initialCards === null ? null : connection(initialCards);
  const cache = options.cache ?? new InMemoryCache();

  return renderWithIntl(
    <MockedProvider mocks={mocks as never} cache={cache}>
      <UndoDeleteProvider>
        <CardsClient
          cardgroupId={CG_ID}
          cardgroupName="Test Cardgroup"
          initialConnection={initialConn}
          sectionHeader={
            options.sectionHeader ?? (({ totalCount }) => <h2>Cards ({totalCount})</h2>)
          }
        />
      </UndoDeleteProvider>
    </MockedProvider>,
  );
}

function addButtonHeader({
  totalCount,
  onAddCard,
}: {
  totalCount: number;
  onAddCard?: () => void;
}) {
  return (
    <div>
      <span>Cards ({totalCount})</span>
      <button type="button" onClick={onAddCard}>
        Add card
      </button>
    </div>
  );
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
  leakSpy = installApolloMockLeakSpy({ operationNames: ["CardsByCardgroupConnection"] });
  ioCallbacks = [];
  lastUndoAction = undefined;
  mockUsePathname.mockReturnValue("/cardgroups/cg-1/edit");
  vi.stubGlobal("IntersectionObserver", FakeIntersectionObserver);
});

afterEach(() => {
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
  vi.useRealTimers();
  leakSpy.assertNoLeaks();
  leakSpy.teardown();
});

function Harness({ initialConn }: { initialConn: ReturnType<typeof connection> }) {
  return (
    <CardsClient
      cardgroupId={CG_ID}
      cardgroupName="Test Cardgroup"
      initialConnection={initialConn}
      sectionHeader={({ totalCount }) => <h2>Cards ({totalCount})</h2>}
    />
  );
}

describe("<CardsClient>", () => {
  it("a card added before a remount survives a stale server page", () => {
    const cache = new InMemoryCache();
    const first = renderClient([], [CARD_1], { cache });
    cache.writeQuery({
      query: CardsByCardgroupConnectionDocument,
      variables: DEFAULT_VARS,
      data: { cardsByCardgroupConnection: connection([CARD_1, CARD_2]) },
    });
    first.unmount();

    renderClient([], [CARD_1], { cache });
    expect(screen.getByText(CARD_2.front)).toBeInTheDocument();
  });

  it("renders existing cards", () => {
    renderClient([]);
    expect(screen.getByText("Hello")).toBeInTheDocument();
    expect(screen.getByText("Bye")).toBeInTheDocument();
  });

  it("section Add card button opens the Add card sheet with empty defaults", async () => {
    const user = userEvent.setup();
    renderClient([], [], { sectionHeader: addButtonHeader });

    await user.click(screen.getByRole("button", { name: /add card/i }));

    expect(screen.getByRole("heading", { name: /add card/i })).toBeInTheDocument();
    expect(screen.getByLabelText(/front/i)).toHaveValue("");
    expect(screen.getByLabelText(/back/i)).toHaveValue("");
  });

  it("clean Add card dismiss closes without asking before discarding", async () => {
    const user = userEvent.setup();
    renderClient([], [], { sectionHeader: addButtonHeader });

    await user.click(screen.getByRole("button", { name: /add card/i }));
    await user.click(screen.getByRole("button", { name: /cancel/i }));

    await waitFor(() => {
      expect(screen.queryByRole("heading", { name: /add card/i })).not.toBeInTheDocument();
    });
    expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument();
  });

  it("dirty Add card dismiss asks before discarding", async () => {
    const user = userEvent.setup();
    renderClient([], [], { sectionHeader: addButtonHeader });

    await user.click(screen.getByRole("button", { name: /add card/i }));
    await user.type(screen.getByLabelText(/front/i), "Hello");
    await user.click(screen.getByRole("button", { name: /cancel/i }));

    expect(screen.getByRole("alertdialog")).toBeInTheDocument();
    expect(screen.getByDisplayValue("Hello")).toBeInTheDocument();
  });

  it("successful create inserts the card into the active connection, keeps the sheet open, and shows the counter", async () => {
    const user = userEvent.setup();
    const cache = new InMemoryCache();
    cache.writeQuery({
      query: CardsByCardgroupConnectionDocument,
      variables: DEFAULT_VARS,
      data: { cardsByCardgroupConnection: connection([CARD_1, CARD_2]) },
    });

    renderClient([makeCreateMock({ front: "New front", back: "New back" })], [CARD_1, CARD_2], {
      cache,
      sectionHeader: addButtonHeader,
    });

    await user.click(screen.getByRole("button", { name: /add card/i }));
    await user.type(screen.getByLabelText(/front/i), "New front");
    await user.type(screen.getByLabelText(/back/i), "New back");
    await user.click(screen.getByRole("button", { name: /^add$/i }));

    expect(await screen.findByText("New front")).toBeInTheDocument();
    expect(screen.getByText("Cards (3)")).toBeInTheDocument();
    expect(await screen.findByTestId("add-card-added-count")).toBeInTheDocument();
    const dialog = screen.getByRole("dialog");
    expect(within(dialog).getByLabelText(/front/i)).toHaveValue("");
    expect(
      cache.readQuery({
        query: CardsByCardgroupConnectionDocument,
        variables: DEFAULT_VARS,
      })?.cardsByCardgroupConnection.totalCount,
    ).toBe(3);
  });

  it("successful create while search is active updates the unfiltered cache without polluting filtered results", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime.bind(vi) });
    const cache = new InMemoryCache();
    cache.writeQuery({
      query: CardsByCardgroupConnectionDocument,
      variables: DEFAULT_VARS,
      data: { cardsByCardgroupConnection: connection([CARD_1, CARD_2]) },
    });
    cache.writeQuery({
      query: CardsByCardgroupConnectionDocument,
      variables: { ...DEFAULT_VARS, search: "hello" },
      data: { cardsByCardgroupConnection: connection([CARD_1]) },
    });

    renderClient([makeCreateMock({ front: "Zebra", back: "Cebra" })], [CARD_1, CARD_2], {
      cache,
      sectionHeader: addButtonHeader,
    });

    await user.type(screen.getByTestId("cards-search-input"), "hello");
    await vi.advanceTimersByTimeAsync(300);
    await waitFor(() => {
      expect(screen.queryByText("Bye")).not.toBeInTheDocument();
    });

    await user.click(screen.getByRole("button", { name: /add card/i }));
    await user.type(screen.getByLabelText(/front/i), "Zebra");
    await user.type(screen.getByLabelText(/back/i), "Cebra");
    await user.click(screen.getByRole("button", { name: /^add$/i }));

    expect(await screen.findByTestId("add-card-added-count")).toBeInTheDocument();
    expect(screen.queryByText("Zebra")).not.toBeInTheDocument();
    expect(screen.getByText("Cards (1)")).toBeInTheDocument();

    const dialog = screen.getByRole("dialog");
    await user.click(within(dialog).getByRole("button", { name: /cancel/i }));

    await user.clear(screen.getByTestId("cards-search-input"));
    await vi.advanceTimersByTimeAsync(300);

    await waitFor(() => {
      expect(screen.getByText("Zebra")).toBeInTheDocument();
    });
    expect(screen.getByText("Cards (3)")).toBeInTheDocument();
  });

  it("shows the duplicate confirmation from the card list", async () => {
    const user = userEvent.setup();
    renderClient(
      [makeCreateMock({ front: "Hello", back: "Hola", duplicateMessage: "Already exists" })],
      [],
      { sectionHeader: addButtonHeader },
    );

    await user.click(screen.getByRole("button", { name: /add card/i }));
    await user.type(screen.getByLabelText(/front/i), "Hello");
    await user.type(screen.getByLabelText(/back/i), "Hola");
    await user.click(screen.getByRole("button", { name: /^add$/i }));

    expect(await screen.findByRole("alertdialog")).toHaveTextContent("Existing back");
  });

  it("create mutation thrown errors keep Add card open and show the CardForm error banner", async () => {
    const user = userEvent.setup();
    const consoleErrorSpy = vi.spyOn(console, "error").mockImplementation(() => {});
    renderClient(
      [
        makeCreateMock({
          front: "Hello",
          back: "Hola",
          errors: [new GraphQLError("backend exploded", { extensions: { code: "INTERNAL" } })],
        }),
      ],
      [],
      { sectionHeader: addButtonHeader },
    );

    await user.click(screen.getByRole("button", { name: /add card/i }));
    await user.type(screen.getByLabelText(/front/i), "Hello");
    await user.type(screen.getByLabelText(/back/i), "Hola");
    await user.click(screen.getByRole("button", { name: /^add$/i }));

    expect(await screen.findByRole("alert")).toHaveTextContent(enMessages.Errors.internal);
    expect(screen.getByRole("heading", { name: /add card/i })).toBeInTheDocument();
    expect(screen.getByLabelText(/front/i)).toHaveValue("Hello");

    consoleErrorSpy.mockRestore();
  });

  it("clears a thrown create error after closing and reopening the Add card sheet", async () => {
    const user = userEvent.setup();
    const consoleErrorSpy = vi.spyOn(console, "error").mockImplementation(() => {});
    renderClient(
      [
        makeCreateMock({
          front: "Hello",
          back: "Hola",
          errors: [new GraphQLError("backend exploded", { extensions: { code: "INTERNAL" } })],
        }),
      ],
      [],
      { sectionHeader: addButtonHeader },
    );

    await user.click(screen.getByRole("button", { name: /add card/i }));
    await user.type(screen.getByLabelText(/front/i), "Hello");
    await user.type(screen.getByLabelText(/back/i), "Hola");
    await user.click(screen.getByRole("button", { name: /^add$/i }));

    expect(await screen.findByRole("alert")).toHaveTextContent(enMessages.Errors.internal);
    await user.click(screen.getByRole("button", { name: /cancel/i }));
    await user.click(screen.getByRole("button", { name: /discard/i }));

    await waitFor(() => {
      expect(screen.queryByRole("heading", { name: /add card/i })).not.toBeInTheDocument();
    });
    await user.click(screen.getByRole("button", { name: /add card/i }));

    expect(screen.queryByRole("alert")).not.toBeInTheDocument();

    consoleErrorSpy.mockRestore();
  });

  it("matching flamingo:add-card event opens the Add card sheet and prevents navigation fallback", async () => {
    renderClient([]);

    const event = new CustomEvent("flamingo:add-card", {
      cancelable: true,
      detail: { cardgroupId: CG_ID },
    });
    const dispatchResult = window.dispatchEvent(event);

    expect(dispatchResult).toBe(false);
    expect(event.defaultPrevented).toBe(true);
    expect(await screen.findByRole("heading", { name: /add card/i })).toBeInTheDocument();
  });

  it("does not render a create form (Add a card heading absent)", () => {
    renderClient([]);
    expect(screen.queryByText(/add a card/i)).toBeNull();
    expect(screen.queryByRole("button", { name: /^add$/i })).toBeNull();
  });

  it("clicking the row text opens edit mode in a sheet and Cancel reverts to view", async () => {
    const user = userEvent.setup();
    renderClient([]);

    await user.click(screen.getByTestId("card-edit-target-c-1"));

    expect(screen.getByRole("heading", { name: /edit card/i })).toBeInTheDocument();
    expect(screen.getAllByTestId("swipeable-row-mock")).toHaveLength(2);
    const editFrontInput = screen.getByLabelText(/front/i) as HTMLElement;
    expect(editFrontInput).toHaveValue("Hello");

    await user.click(screen.getByRole("button", { name: /cancel/i }));

    await waitFor(() => {
      expect(screen.queryByRole("button", { name: /cancel/i })).not.toBeInTheDocument();
    });
    expect(screen.getByText("Hello")).toBeInTheDocument();
  });

  it("keyboard Enter on the row text enters edit mode", async () => {
    const user = userEvent.setup();
    renderClient([]);

    const target = screen.getByTestId("card-edit-target-c-1");
    target.focus();
    await user.keyboard("{Enter}");

    expect(screen.getByLabelText(/front/i)).toBeInTheDocument();
  });

  it("clicking the checkbox toggles selection without entering edit mode", async () => {
    const user = userEvent.setup();
    renderClient([]);

    await user.click(screen.getByTestId("card-select-c-1"));

    expect(screen.getByTestId("cards-bulk-action-bar")).toBeInTheDocument();
    expect(screen.queryByLabelText(/^front$/i)).toBeNull();
  });

  it("clicking the Delete icon does not enter edit mode and does not open AlertDialog", async () => {
    const user = userEvent.setup();
    const cache = new InMemoryCache();
    cache.writeQuery({
      query: CardsByCardgroupConnectionDocument,
      variables: DEFAULT_VARS,
      data: { cardsByCardgroupConnection: connection([CARD_1, CARD_2]) },
    });

    renderClient([], [CARD_1, CARD_2], { cache });

    await user.click(screen.getByTestId("card-delete-c-1"));

    expect(screen.queryByLabelText(/^front$/i)).toBeNull();
    expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument();
  });

  it("edit save calls updateCard mutation and shows updated values", async () => {
    const user = userEvent.setup();
    const updatedCard = { ...CARD_1, front: "Hello updated", back: "Hola updated" };
    const mock = makeUpdateMock(
      "c-1",
      { front: "Hello updated", back: "Hola updated" },
      updatedCard,
    );

    const cache = new InMemoryCache();
    cache.writeQuery({
      query: CardsByCardgroupConnectionDocument,
      variables: DEFAULT_VARS,
      data: { cardsByCardgroupConnection: connection([CARD_1, CARD_2]) },
    });

    renderClient([mock], [CARD_1, CARD_2], { cache });

    await user.click(screen.getByTestId("card-edit-target-c-1"));

    expect(screen.getByRole("heading", { name: /edit card/i })).toBeInTheDocument();
    expect(screen.getAllByTestId("swipeable-row-mock")).toHaveLength(2);
    const editFrontInput = screen.getByLabelText(/front/i) as HTMLElement;
    await user.clear(editFrontInput);
    await user.type(editFrontInput, "Hello updated");

    const editBackInput = screen.getByLabelText(/back/i) as HTMLElement;
    await user.clear(editBackInput);
    await user.type(editBackInput, "Hola updated");

    await user.click(screen.getByRole("button", { name: /^save$/i }));

    await waitFor(() => {
      expect(screen.queryByRole("heading", { name: /edit card/i })).not.toBeInTheDocument();
    });
    expect(screen.getByText("Hello updated")).toBeInTheDocument();
  });

  it("edit save failure keeps the sheet open and shows the inline error", async () => {
    const user = userEvent.setup();

    const mock = {
      request: {
        query: UpdateCardDocument,
        variables: { id: "c-1", input: { front: "Changed", back: "Hola" } },
      },
      result: {
        errors: [
          new GraphQLError("front rejected by server", {
            extensions: { code: "BAD_USER_INPUT", field: "front" },
          }),
        ],
      },
    };

    renderClient([mock], [CARD_1]);

    await user.click(screen.getByTestId("card-edit-target-c-1"));
    expect(screen.getByRole("heading", { name: /edit card/i })).toBeInTheDocument();
    expect(screen.getAllByTestId("swipeable-row-mock")).toHaveLength(1);

    const editFrontInput = screen.getByLabelText(/front/i) as HTMLElement;
    await user.clear(editFrontInput);
    expect(await screen.findByText(enMessages.Validation.required)).toBeInTheDocument();
    await user.type(editFrontInput, "Changed");

    await user.click(screen.getByRole("button", { name: /^save$/i }));

    await waitFor(() => {
      expect(screen.getByText(enMessages.Validation.rejected)).toBeInTheDocument();
      expect(screen.queryByText("front rejected by server")).not.toBeInTheDocument();
    });

    expect(screen.getByRole("heading", { name: /edit card/i })).toBeInTheDocument();
    expect(screen.getByLabelText(/front/i)).toBeInTheDocument();
    expect(screen.getByRole("button", { name: /^save$/i })).toBeInTheDocument();
  });

  it("delete via Snackbar: row disappears immediately, mutation fires after 5s", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime.bind(vi) });

    let mutationFired = false;
    const deleteMock = {
      request: { query: DeleteCardDocument, variables: { id: "c-1" } },
      result: () => {
        mutationFired = true;
        return { data: { deleteCard: true } };
      },
    };

    const cache = new InMemoryCache();
    cache.writeQuery({
      query: CardsByCardgroupConnectionDocument,
      variables: DEFAULT_VARS,
      data: { cardsByCardgroupConnection: connection([CARD_1, CARD_2]) },
    });

    renderClient([deleteMock], [CARD_1, CARD_2], { cache });

    await user.click(screen.getByTestId("card-delete-c-1"));

    await waitFor(() => {
      expect(screen.queryByText("Hello")).not.toBeInTheDocument();
    });
    expect(mutationFired).toBe(false);

    await vi.advanceTimersByTimeAsync(5000);

    await waitFor(() => {
      expect(mutationFired).toBe(true);
    });
  });

  it("delete then Undo within 5s restores the row and does NOT fire DELETE", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime.bind(vi) });

    let mutationFired = false;
    const deleteMock = {
      request: { query: DeleteCardDocument, variables: { id: "c-1" } },
      result: () => {
        mutationFired = true;
        return { data: { deleteCard: true } };
      },
    };

    const cache = new InMemoryCache();
    cache.writeQuery({
      query: CardsByCardgroupConnectionDocument,
      variables: DEFAULT_VARS,
      data: { cardsByCardgroupConnection: connection([CARD_1, CARD_2]) },
    });

    renderClient([deleteMock], [CARD_1, CARD_2], { cache });

    await user.click(screen.getByTestId("card-delete-c-1"));

    await waitFor(() => {
      expect(screen.queryByText("Hello")).not.toBeInTheDocument();
    });

    expect(lastUndoAction).toBeDefined();
    if (lastUndoAction) lastUndoAction();

    await vi.advanceTimersByTimeAsync(6000);

    expect(mutationFired).toBe(false);

    await waitFor(() => {
      expect(screen.getByText("Hello")).toBeInTheDocument();
    });
    // MockedProvider warns about unmatched requests but allows unused mocks.
  });

  function renderOverlappingDeletes(mocks: unknown[] = []) {
    renderClient(mocks, [CARD_1, CARD_2, CARD_3]);
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime.bind(vi) });
    const rowButton = (row: typeof CARD_1) => screen.getByTestId(`card-delete-${row.id}`);
    return {
      deleteRow: (row: typeof CARD_1) => user.click(rowButton(row)),
      expectRows: (...rows: (typeof CARD_1)[]) =>
        expect(screen.getAllByTestId(/^card-delete-/)).toEqual(rows.map(rowButton)),
    };
  }

  it("undoing two overlapping deletes restores both rows", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    const { deleteRow, expectRows } = renderOverlappingDeletes();

    await deleteRow(CARD_1);
    const undoFirst = lastUndoAction;
    await deleteRow(CARD_3);
    const undoThird = lastUndoAction;
    await waitFor(() => expectRows(CARD_2));
    expect(undoFirst).toBeTypeOf("function");
    expect(undoThird).toBeTypeOf("function");

    act(() => undoFirst?.());
    await waitFor(() => expectRows(CARD_1, CARD_2));
    act(() => undoThird?.());
    await waitFor(() => expectRows(CARD_1, CARD_2, CARD_3));
  });

  it("a failed commit restores only its own row", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    const successfulDelete = vi.fn(() => ({ data: { deleteCard: true } }));
    const { deleteRow, expectRows } = renderOverlappingDeletes([
      {
        request: { query: DeleteCardDocument, variables: { id: CARD_2.id } },
        delay: 6000,
        result: { errors: [new GraphQLError("Forbidden", { extensions: { code: "FORBIDDEN" } })] },
      },
      {
        request: { query: DeleteCardDocument, variables: { id: CARD_1.id } },
        delay: 0,
        result: successfulDelete,
      },
    ]);

    await deleteRow(CARD_2);
    await act(() => vi.advanceTimersByTimeAsync(5000));
    await deleteRow(CARD_1);
    await act(() => vi.advanceTimersByTimeAsync(5100));
    expect(successfulDelete).toHaveBeenCalledOnce();
    expectRows(CARD_3);

    await act(() => vi.advanceTimersByTimeAsync(1000));
    expect(screen.getByTestId("cards-delete-error")).toBeInTheDocument();
    expectRows(CARD_2, CARD_3);
  });

  it("pathname change flushes pending delete, firing DELETE immediately", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime.bind(vi) });

    let mutationFired = false;
    const deleteMock = {
      request: { query: DeleteCardDocument, variables: { id: "c-1" } },
      result: () => {
        mutationFired = true;
        return { data: { deleteCard: true } };
      },
    };

    const cache = new InMemoryCache();
    cache.writeQuery({
      query: CardsByCardgroupConnectionDocument,
      variables: DEFAULT_VARS,
      data: { cardsByCardgroupConnection: connection([CARD_1, CARD_2]) },
    });

    const initialConn = connection([CARD_1, CARD_2]);

    const { rerender } = renderWithIntl(
      <MockedProvider mocks={[deleteMock] as never} cache={cache}>
        <UndoDeleteProvider>
          <Harness initialConn={initialConn} />
        </UndoDeleteProvider>
      </MockedProvider>,
    );

    await user.click(screen.getByTestId("card-delete-c-1"));

    await waitFor(() => {
      expect(screen.queryByText("Hello")).not.toBeInTheDocument();
    });
    expect(mutationFired).toBe(false);

    mockUsePathname.mockReturnValue("/cardgroups");
    rerender(
      <MockedProvider mocks={[deleteMock] as never} cache={cache}>
        <UndoDeleteProvider>
          <Harness initialConn={initialConn} />
        </UndoDeleteProvider>
      </MockedProvider>,
    );

    await waitFor(() => {
      expect(mutationFired).toBe(true);
    });
  });

  it("search debounces by 300ms and fires exactly one network request", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime.bind(vi) });

    const cache = new InMemoryCache();
    cache.writeQuery({
      query: CardsByCardgroupConnectionDocument,
      variables: DEFAULT_VARS,
      data: { cardsByCardgroupConnection: connection([CARD_1, CARD_2]) },
    });

    let searchCalls = 0;
    const searchMock = {
      request: {
        query: CardsByCardgroupConnectionDocument,
        variables: { ...DEFAULT_VARS, search: "hello" },
      },
      result: () => {
        searchCalls += 1;
        return { data: { cardsByCardgroupConnection: connection([CARD_1]) } };
      },
    };

    renderClient([searchMock], [CARD_1, CARD_2], { cache });

    const input = screen.getByTestId("cards-search-input");
    await user.type(input, "hello");

    expect(searchCalls).toBe(0);

    await vi.advanceTimersByTimeAsync(300);

    await waitFor(() => {
      expect(searchCalls).toBe(1);
    });
  });

  it("searchQuery change resets fetchingRef and fetchMoreError", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime.bind(vi) });

    const page1 = connection([CARD_1, CARD_2], true);
    const cache = new InMemoryCache();
    cache.writeQuery({
      query: CardsByCardgroupConnectionDocument,
      variables: DEFAULT_VARS,
      data: { cardsByCardgroupConnection: page1 },
    });

    const initialMock = {
      request: { query: CardsByCardgroupConnectionDocument, variables: DEFAULT_VARS },
      result: { data: { cardsByCardgroupConnection: page1 } },
    };

    const searchMock = {
      request: {
        query: CardsByCardgroupConnectionDocument,
        variables: { ...DEFAULT_VARS, search: "hello" },
      },
      result: { data: { cardsByCardgroupConnection: connection([CARD_1]) } },
    };

    renderClient([initialMock, searchMock], [CARD_1, CARD_2], { cache });

    const input = screen.getByTestId("cards-search-input");
    await user.type(input, "hello");
    await vi.advanceTimersByTimeAsync(300);

    await waitFor(() => {
      expect(screen.queryByText("Bye")).not.toBeInTheDocument();
      expect(screen.getByText("Hello")).toBeInTheDocument();
    });
  });

  it("renders no-hits state with Clear search button when search has zero matches", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime.bind(vi) });

    const cache = new InMemoryCache();
    cache.writeQuery({
      query: CardsByCardgroupConnectionDocument,
      variables: DEFAULT_VARS,
      data: { cardsByCardgroupConnection: connection([CARD_1, CARD_2]) },
    });

    const searchMock = {
      request: {
        query: CardsByCardgroupConnectionDocument,
        variables: { ...DEFAULT_VARS, search: "xyz" },
      },
      result: { data: { cardsByCardgroupConnection: connection([]) } },
    };

    renderClient([searchMock], [CARD_1, CARD_2], { cache });

    const input = screen.getByTestId("cards-search-input") as HTMLInputElement;
    await user.type(input, "xyz");
    await vi.advanceTimersByTimeAsync(300);

    await waitFor(() => {
      expect(screen.getByTestId("cards-empty-search")).toBeInTheDocument();
    });
    expect(screen.getByText(/No cards match "xyz"/)).toBeInTheDocument();

    await user.click(screen.getByTestId("cards-clear-search"));

    await waitFor(() => {
      expect(input.value).toBe("");
    });
    await waitFor(() => {
      expect(screen.getByText("Hello")).toBeInTheDocument();
      expect(screen.getByText("Bye")).toBeInTheDocument();
    });
  });

  it("renders no-cards empty state copy when totalCount is 0", () => {
    renderClient([], []);

    expect(screen.getByTestId("cards-empty")).toBeInTheDocument();
    expect(screen.getByText("Add some new cards to get started.")).toBeInTheDocument();
  });

  it("bulk delete still requires AlertDialog confirmation (not scheduleDelete)", async () => {
    const user = userEvent.setup();

    const cache = new InMemoryCache();
    cache.writeQuery({
      query: CardsByCardgroupConnectionDocument,
      variables: DEFAULT_VARS,
      data: { cardsByCardgroupConnection: connection([CARD_1, CARD_2]) },
    });

    renderClient([], [CARD_1, CARD_2], { cache });

    await user.click(screen.getByTestId("card-select-c-1"));

    await user.click(screen.getByTestId("cards-bulk-delete-button"));

    expect(await screen.findByRole("alertdialog")).toBeInTheDocument();
    expect(screen.getByText(/Delete 1 cards\?/)).toBeInTheDocument();
  });

  it("UNAUTHENTICATED on delete (after timer) surfaces banner via cards-delete-error", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime.bind(vi) });

    const errorMock = {
      request: { query: DeleteCardDocument, variables: { id: "c-1" } },
      result: {
        errors: [new GraphQLError("Unauthenticated", { extensions: { code: "UNAUTHENTICATED" } })],
      },
    };

    const cache = new InMemoryCache();
    cache.writeQuery({
      query: CardsByCardgroupConnectionDocument,
      variables: DEFAULT_VARS,
      data: { cardsByCardgroupConnection: connection([CARD_1]) },
    });

    renderClient([errorMock], [CARD_1], { cache });

    await user.click(screen.getByTestId("card-delete-c-1"));

    await vi.advanceTimersByTimeAsync(5000);

    await waitFor(() => {
      expect(screen.getByTestId("cards-delete-error")).toBeInTheDocument();
    });
    expect(screen.getByText(enMessages.Errors.unauthenticated)).toBeInTheDocument();
  });

  it("useQuery error renders banner with cards-query-error testid", async () => {
    const queryErrorMock = {
      request: {
        query: CardsByCardgroupConnectionDocument,
        variables: DEFAULT_VARS,
      },
      result: {
        errors: [new GraphQLError("boom", { extensions: { code: "INTERNAL" } })],
      },
    };

    renderClient([queryErrorMock], null);

    const banner = await screen.findByTestId("cards-query-error");
    expect(banner).toHaveTextContent(enMessages.Errors.internal);
  });

  it("wraps each card row in SwipeableRow", () => {
    renderClient([]);
    const wrappers = screen.getAllByTestId("swipeable-row-mock");
    expect(wrappers).toHaveLength(2);
  });

  it("disables SwipeableRow when selection mode is active", async () => {
    const user = userEvent.setup();
    renderClient([]);

    const wrappersBefore = screen.getAllByTestId("swipeable-row-mock");
    for (const w of wrappersBefore) {
      expect(w).toHaveAttribute("data-disabled", "false");
    }

    await user.click(screen.getByTestId("card-select-c-1"));

    const wrappersAfter = screen.getAllByTestId("swipeable-row-mock");
    for (const w of wrappersAfter) {
      expect(w).toHaveAttribute("data-disabled", "true");
    }
  });

  it("disables SwipeableRow for the row currently in edit mode", async () => {
    const user = userEvent.setup();
    renderClient([]);

    await user.click(screen.getByTestId("card-edit-target-c-1"));

    const editingRow = screen
      .getByTestId("card-edit-target-c-1")
      .closest('[data-testid="swipeable-row-mock"]');
    const idleRow = screen
      .getByTestId("card-edit-target-c-2")
      .closest('[data-testid="swipeable-row-mock"]');

    expect(editingRow).toHaveAttribute("data-disabled", "true");
    expect(idleRow).toHaveAttribute("data-disabled", "false");
  });

  it("optimistic per-row delete works under active search filter", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime.bind(vi) });

    const APPLE_1 = {
      __typename: "Card" as const,
      id: "c-apple-1",
      front: "apple",
      back: "ringo",
      userCardState: userCardState("2024-06-15", 0),
      cardgroupId: CG_ID,
    };
    const APPLE_2 = {
      __typename: "Card" as const,
      id: "c-apple-2",
      front: "apple pie",
      back: "torta",
      userCardState: userCardState("2024-06-15", 0),
      cardgroupId: CG_ID,
    };

    const cache = new InMemoryCache();
    cache.writeQuery({
      query: CardsByCardgroupConnectionDocument,
      variables: DEFAULT_VARS,
      data: { cardsByCardgroupConnection: connection([APPLE_1, APPLE_2]) },
    });

    let searchCalls = 0;
    const searchMock = {
      request: {
        query: CardsByCardgroupConnectionDocument,
        variables: { ...DEFAULT_VARS, search: "apple" },
      },
      result: () => {
        searchCalls += 1;
        return { data: { cardsByCardgroupConnection: connection([APPLE_1, APPLE_2]) } };
      },
    };

    const deleteMock = {
      request: { query: DeleteCardDocument, variables: { id: APPLE_1.id } },
      result: { data: { deleteCard: true } },
    };

    renderClient([searchMock, deleteMock], [APPLE_1, APPLE_2], { cache });

    const input = screen.getByTestId("cards-search-input");
    await user.type(input, "apple");
    await vi.advanceTimersByTimeAsync(300);

    // Deleting before the debounced search settles can target the wrong cache key.
    await waitFor(() => {
      expect(searchCalls).toBe(1);
    });
    await waitFor(() => {
      const entry = cache.readQuery({
        query: CardsByCardgroupConnectionDocument,
        variables: { ...DEFAULT_VARS, search: "apple" },
      });
      expect(entry?.cardsByCardgroupConnection.edges).toHaveLength(2);
    });

    await user.click(screen.getByTestId(`card-delete-${APPLE_1.id}`));

    await waitFor(() => {
      const searchKeyAfter = cache.readQuery({
        query: CardsByCardgroupConnectionDocument,
        variables: { ...DEFAULT_VARS, search: "apple" },
      });
      expect(searchKeyAfter?.cardsByCardgroupConnection.edges).toHaveLength(1);
      expect(searchKeyAfter?.cardsByCardgroupConnection.edges[0]?.node.id).toBe(APPLE_2.id);
    });
  });

  it("bulk delete works under active search filter", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime.bind(vi) });

    const APPLE_1 = {
      __typename: "Card" as const,
      id: "c-apple-1",
      front: "apple",
      back: "ringo",
      userCardState: userCardState("2024-06-15", 0),
      cardgroupId: CG_ID,
    };
    const APPLE_2 = {
      __typename: "Card" as const,
      id: "c-apple-2",
      front: "apple pie",
      back: "torta",
      userCardState: userCardState("2024-06-15", 0),
      cardgroupId: CG_ID,
    };

    const cache = new InMemoryCache();
    cache.writeQuery({
      query: CardsByCardgroupConnectionDocument,
      variables: DEFAULT_VARS,
      data: { cardsByCardgroupConnection: connection([APPLE_1, APPLE_2]) },
    });

    const searchMock = {
      request: {
        query: CardsByCardgroupConnectionDocument,
        variables: { ...DEFAULT_VARS, search: "apple" },
      },
      result: { data: { cardsByCardgroupConnection: connection([APPLE_1, APPLE_2]) } },
    };

    const bulkDeleteMock = {
      request: {
        query: DeleteCardsDocument,
        variables: { ids: [APPLE_1.id, APPLE_2.id] },
      },
      result: { data: { deleteCards: 2 } },
    };

    renderClient([searchMock, bulkDeleteMock], [APPLE_1, APPLE_2], { cache });

    const input = screen.getByTestId("cards-search-input");
    await user.type(input, "apple");
    await vi.advanceTimersByTimeAsync(300);

    await waitFor(() => {
      expect(screen.getByText("apple")).toBeInTheDocument();
      expect(screen.getByText("apple pie")).toBeInTheDocument();
    });

    await user.click(screen.getByTestId(`card-select-${APPLE_1.id}`));
    await user.click(screen.getByTestId(`card-select-${APPLE_2.id}`));

    await user.click(screen.getByTestId("cards-bulk-delete-button"));
    await user.click(screen.getByTestId("cards-bulk-confirm"));

    await waitFor(() => {
      expect(screen.queryByText("apple")).not.toBeInTheDocument();
    });
    expect(screen.queryByText("apple pie")).not.toBeInTheDocument();
  });

  // Error messages can contain PII. See .claude/rules/frontend-rsc-error-handling.md.
  it("bulk delete rejection logs structured payload without err.message", async () => {
    const user = userEvent.setup();

    const cache = new InMemoryCache();
    cache.writeQuery({
      query: CardsByCardgroupConnectionDocument,
      variables: DEFAULT_VARS,
      data: { cardsByCardgroupConnection: connection([CARD_1]) },
    });

    const bulkDeleteErrorMock = {
      request: {
        query: DeleteCardsDocument,
        variables: { ids: [CARD_1.id] },
      },
      result: {
        errors: [new GraphQLError("forbidden", { extensions: { code: "FORBIDDEN" } })],
      },
    };

    renderClient([bulkDeleteErrorMock], [CARD_1], { cache });

    expect(await screen.findByText("Hello")).toBeInTheDocument();

    const consoleErrorSpy = vi.spyOn(console, "error").mockImplementation(() => {});

    await user.click(screen.getByTestId(`card-select-${CARD_1.id}`));
    await user.click(screen.getByTestId("cards-bulk-delete-button"));
    await user.click(screen.getByTestId("cards-bulk-confirm"));

    await waitFor(() => {
      expect(consoleErrorSpy).toHaveBeenCalledWith(
        "[CardsClient] bulk delete rejection",
        expect.objectContaining({
          name: expect.any(String),
          cardgroupId: CG_ID,
          ids: [CARD_1.id],
        }),
      );
    });

    const errorCall = consoleErrorSpy.mock.calls.find(
      (call) => call[0] === "[CardsClient] bulk delete rejection",
    );
    expect(errorCall?.[1]).not.toHaveProperty("message");

    expect(await screen.findByTestId("cards-bulk-delete-error")).toBeInTheDocument();

    consoleErrorSpy.mockRestore();
  });

  // Browsers may cancel pending fetches on beforeunload, so delivery is uncertain.
  it("beforeunload event triggers flushPendingDeletes", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime.bind(vi) });

    let mutationFired = false;
    const deleteMock = {
      request: { query: DeleteCardDocument, variables: { id: "c-1" } },
      result: () => {
        mutationFired = true;
        return { data: { deleteCard: true } };
      },
    };

    const cache = new InMemoryCache();
    cache.writeQuery({
      query: CardsByCardgroupConnectionDocument,
      variables: DEFAULT_VARS,
      data: { cardsByCardgroupConnection: connection([CARD_1, CARD_2]) },
    });

    renderClient([deleteMock], [CARD_1, CARD_2], { cache });

    await user.click(screen.getByTestId("card-delete-c-1"));

    await waitFor(() => {
      expect(screen.queryByText("Hello")).not.toBeInTheDocument();
    });
    expect(mutationFired).toBe(false);

    // Keep console.warn calls visible to the leak spy.
    const consoleWarnSpy = vi.spyOn(console, "warn");

    window.dispatchEvent(new Event("beforeunload"));

    await waitFor(() => {
      expect(mutationFired).toBe(true);
    });

    expect(consoleWarnSpy).toHaveBeenCalledWith(
      "[UndoDeleteProvider] flushPendingDeletes on beforeunload — may be cancelled by browser",
    );
    consoleWarnSpy.mockRestore();
  });

  it("beforeunload event does nothing when no pending deletes exist", async () => {
    const cache = new InMemoryCache();
    cache.writeQuery({
      query: CardsByCardgroupConnectionDocument,
      variables: DEFAULT_VARS,
      data: { cardsByCardgroupConnection: connection([CARD_1, CARD_2]) },
    });
    renderClient([], [CARD_1, CARD_2], { cache });

    const consoleWarnSpy = vi.spyOn(console, "warn");

    window.dispatchEvent(new Event("beforeunload"));

    expect(consoleWarnSpy).not.toHaveBeenCalledWith(
      "[UndoDeleteProvider] flushPendingDeletes on beforeunload — may be cancelled by browser",
    );

    consoleWarnSpy.mockRestore();
  });

  it("fetchMore error shows a banner and logs a redacted structured warn", async () => {
    const cache = new InMemoryCache();
    const page1 = connection([CARD_1, CARD_2], true);
    cache.writeQuery({
      query: CardsByCardgroupConnectionDocument,
      variables: DEFAULT_VARS,
      data: { cardsByCardgroupConnection: page1 },
    });

    const initialMock = {
      request: { query: CardsByCardgroupConnectionDocument, variables: DEFAULT_VARS },
      result: { data: { cardsByCardgroupConnection: page1 } },
    };

    const errorMock = {
      request: {
        query: CardsByCardgroupConnectionDocument,
        variables: { ...DEFAULT_VARS, after: CARD_2.id, withTotalCount: false },
      },
      error: new Error("network failure"),
    };
    renderClient([initialMock, errorMock], [CARD_1, CARD_2], { cache });

    expect(await screen.findByText("Hello")).toBeInTheDocument();

    // Keep console.warn calls visible to the leak spy.
    const consoleWarnSpy = vi.spyOn(console, "warn");

    fireIntersect();

    await waitFor(() => {
      expect(screen.getByTestId("cards-fetch-more-error")).toBeInTheDocument();
    });

    expect(consoleWarnSpy).toHaveBeenCalledWith(
      "[cards-client] fetchMore failed",
      expect.objectContaining({
        name: expect.any(String),
        endCursor: expect.anything(),
      }),
    );

    // Error messages can contain PII.
    const warnCall = consoleWarnSpy.mock.calls.find(
      (call) => call[0] === "[cards-client] fetchMore failed",
    );
    expect(warnCall?.[1]).not.toHaveProperty("message");

    consoleWarnSpy.mockRestore();
  });

  // A network error would bypass the localized fallback.
  it("renders the localized fetchMore-failure banner under the ja locale", async () => {
    const cache = new InMemoryCache();
    const page1 = connection([CARD_1, CARD_2], true);
    cache.writeQuery({
      query: CardsByCardgroupConnectionDocument,
      variables: DEFAULT_VARS,
      data: { cardsByCardgroupConnection: page1 },
    });

    const initialMock = {
      request: { query: CardsByCardgroupConnectionDocument, variables: DEFAULT_VARS },
      result: { data: { cardsByCardgroupConnection: page1 } },
    };

    const { CombinedGraphQLErrors } = await import("@apollo/client/errors");
    const fieldOnlyError = new CombinedGraphQLErrors({
      data: null,
      errors: [{ message: "bad input", extensions: { code: "BAD_USER_INPUT", field: "search" } }],
    });
    const fetchMoreErrorMock = {
      request: {
        query: CardsByCardgroupConnectionDocument,
        variables: { ...DEFAULT_VARS, after: CARD_2.id, withTotalCount: false },
      },
      error: fieldOnlyError,
    };

    renderWithIntl(
      <MockedProvider mocks={[initialMock, fetchMoreErrorMock] as never} cache={cache}>
        <UndoDeleteProvider>
          <CardsClient
            cardgroupId={CG_ID}
            cardgroupName="Test Cardgroup"
            initialConnection={page1}
            sectionHeader={({ totalCount }) => <h2>Cards ({totalCount})</h2>}
          />
        </UndoDeleteProvider>
      </MockedProvider>,
      { locale: "ja", messages: jaMessages },
    );

    expect(await screen.findByText("Hello")).toBeInTheDocument();

    fireIntersect();

    const banner = await screen.findByTestId("cards-fetch-more-error");
    // The language policy keeps CJK literals in the message catalog.
    expect(banner).toHaveTextContent(jaMessages.Cards.fetchMoreFailed);
    expect(banner).not.toHaveTextContent("Could not load more cards");
  });

  it("keeps the row in edit mode and surfaces a field error when updateCard returns InputValidationError", async () => {
    const user = userEvent.setup();

    const mock = {
      request: {
        query: UpdateCardDocument,
        variables: { id: "c-1", input: { front: "Changed", back: "Hola" } },
      },
      result: {
        data: {
          updateCard: {
            __typename: "InputValidationError" as const,
            field: "front",
            message: "front rejected by server",
          },
        },
      },
    };

    renderClient([mock], [CARD_1]);

    await user.click(screen.getByTestId("card-edit-target-c-1"));
    expect(screen.getByRole("heading", { name: /edit card/i })).toBeInTheDocument();

    const editFrontInput = screen.getByLabelText(/front/i) as HTMLElement;
    await user.clear(editFrontInput);
    expect(await screen.findByText(enMessages.Validation.required)).toBeInTheDocument();
    await user.type(editFrontInput, "Changed");

    await user.click(screen.getByRole("button", { name: /^save$/i }));

    await waitFor(() => {
      expect(screen.getByText(enMessages.Validation.rejected)).toBeInTheDocument();
      expect(screen.queryByText("front rejected by server")).not.toBeInTheDocument();
    });

    expect(screen.getByRole("heading", { name: /edit card/i })).toBeInTheDocument();
    expect(screen.getByLabelText(/front/i)).toBeInTheDocument();
    expect(screen.getByRole("button", { name: /^save$/i })).toBeInTheDocument();
    expect(screen.queryByText(/saving/i)).not.toBeInTheDocument();
  });
});

describe("<CardsClient> mobile search takeover", () => {
  it("opens the takeover on flamingo:open-search and renders the input", async () => {
    renderClient([]);
    await screen.findByText("Hello");

    expect(screen.queryByTestId("search-takeover")).not.toBeInTheDocument();

    act(() => {
      window.dispatchEvent(new CustomEvent("flamingo:open-search"));
    });

    expect(screen.getByTestId("search-takeover")).toBeInTheDocument();
    expect(screen.getByTestId("search-takeover-input")).toBeInTheDocument();
  });
});
