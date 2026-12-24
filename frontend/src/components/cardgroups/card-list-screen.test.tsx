// @vitest-environment happy-dom
import { useQuery } from "@apollo/client/react";
import { MockedProvider } from "@apollo/client/testing/react";
import { act, fireEvent, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useMemo, useState } from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { cardsDefaultVars } from "@/features/cards/documents";
import { useCardMutations } from "@/features/cards/use-card-mutations";
import {
  CardsByCardgroupConnectionDocument,
  CreateCardDocument,
  DeleteCardDocument,
  DeleteCardsDocument,
  UpdateCardDocument,
} from "@/generated/graphql";
import { FLAMINGO_EVENT } from "@/lib/events/flamingo-events";
import { UndoDeleteProvider } from "@/lib/undo-delete";
import { renderWithIntl } from "@/test/render-with-intl";
import enMessages from "../../../messages/en.json";

// The render counter relies on each CardRow rendering one unmemoized SwipeableRow child.
let cardRowRenders = 0;
const closedRows = vi.fn();
vi.mock("@/components/cardgroups/swipeable-row", async () => {
  const { forwardRef, useImperativeHandle, useRef } = await import("react");
  return {
    SwipeableRow: forwardRef(function SwipeableRowMock(
      {
        children,
      }: {
        children: React.ReactNode;
        onDelete: () => void;
        disabled?: boolean;
        ariaLabel: string | null;
      },
      ref: React.Ref<{ close(): void }>,
    ) {
      cardRowRenders += 1;
      const rowRef = useRef<HTMLDivElement>(null);
      useImperativeHandle(ref, () => ({
        close: () => closedRows(rowRef.current?.textContent),
      }));
      return (
        <div ref={rowRef} data-testid="swipeable-row-mock">
          {children}
        </div>
      );
    }),
  };
});

import { CardListScreen, type CardListScreenProps } from "./card-list-screen";

beforeEach(() => {
  closedRows.mockClear();
});

type Edge = { cursor: string; node: { id: string; front: string; back: string } };

function makeEdges(n: number): Edge[] {
  return Array.from({ length: n }, (_, i) => ({
    cursor: `cur-${i}`,
    node: { id: `c-${i}`, front: `Front ${i}`, back: `Back ${i}` },
  }));
}

function Harness({
  edges,
  realMutations,
  queryError = null,
}: {
  edges: Edge[];
  realMutations?: CardListScreenProps["mutations"];
  queryError?: unknown;
}) {
  const [input, setInput] = useState("");

  const connection = useMemo<CardListScreenProps["connection"]>(
    () => ({
      edges,
      pageInfo: { hasNextPage: false },
      totalCount: edges.length,
      fetchingMore: false,
      fetchMoreError: null,
      retryFetchMore: () => {},
      sentinelRef: { current: null },
      queryError,
    }),
    [edges, queryError],
  );

  const mutations = useMemo<CardListScreenProps["mutations"]>(
    () => ({
      createCard: async () => ({ status: "success" }),
      overwriteBack: async () => ({ status: "success" }),
      overwriting: false,
      updateCard: async () => ({ status: "success" }),
      deleteRow: () => {},
      deleteCards: async () => undefined,
      creating: false,
      updating: false,
      bulkDeleting: false,
      createError: null,
      updateError: null,
      bulkDeleteError: null,
      deleteRowError: null,
      resetCreateCard: () => {},
    }),
    [],
  );

  const search = {
    searchOpen: false,
    input,
    query: input === "" ? null : input,
    setInput,
    clear: () => setInput(""),
    closeSearch: () => {},
  } as CardListScreenProps["search"];

  return (
    <CardListScreen
      search={search}
      connection={connection}
      mutations={realMutations ?? mutations}
      sectionHeader={({ onAddCard }) => (
        <button type="button" onClick={onAddCard}>
          Add card
        </button>
      )}
      ownerId="g-1"
      addCardEvent={{ name: FLAMINGO_EVENT.addCard, matches: () => false }}
      bulkDeleteLog={{ scope: "[test]", ownerKey: "cardgroupId" }}
      importSheetTitle="Import"
      renderImportForm={() => null}
    />
  );
}

describe("<CardListScreen> row memoization", () => {
  beforeEach(() => {
    cardRowRenders = 0;
  });

  it("does not re-render the loaded gesture rows on a search keystroke", () => {
    const edges = makeEdges(5);
    renderWithIntl(<Harness edges={edges} />);

    expect(cardRowRenders).toBe(5);

    fireEvent.change(screen.getByTestId("cards-search-input"), { target: { value: "a" } });

    expect(cardRowRenders).toBe(5);
  });

  it("re-renders only the toggled row once selection mode is already active", () => {
    const edges = makeEdges(5);
    renderWithIntl(<Harness edges={edges} />);
    expect(cardRowRenders).toBe(5);

    fireEvent.click(screen.getByTestId("card-select-c-0"));
    expect(cardRowRenders).toBe(10);

    const before = cardRowRenders;
    fireEvent.click(screen.getByTestId("card-select-c-1"));
    expect(cardRowRenders).toBe(before + 1);
  });
});

describe("<CardListScreen> swipe-open rows", () => {
  it("closes every other row when a row is tapped for editing", () => {
    renderWithIntl(<Harness edges={makeEdges(3)} />);

    fireEvent.click(screen.getByTestId("card-edit-target-c-1"));

    expect(closedRows).toHaveBeenCalledTimes(2);
    expect(closedRows).toHaveBeenCalledWith(expect.stringContaining("Front 0"));
    expect(closedRows).toHaveBeenCalledWith(expect.stringContaining("Front 2"));
  });
});

const ownerId = "g-1";
const queryVariables = cardsDefaultVars(ownerId);

function MutationHarness() {
  const mutations = useCardMutations({ cardgroupId: ownerId, queryVariables });
  return <Harness edges={makeEdges(1)} realMutations={mutations} />;
}

function QueryHarness() {
  const { error } = useQuery(CardsByCardgroupConnectionDocument, { variables: queryVariables });
  return <Harness edges={[]} queryError={error} />;
}

describe("<CardListScreen> error banners", () => {
  it("shows the not-found banner when deleteCard is rejected with BAD_USER_INPUT on id", async () => {
    vi.useFakeTimers();
    try {
      const deleteMock = {
        request: { query: DeleteCardDocument, variables: { id: "c-0" } },
        delay: 0,
        result: {
          errors: [{ message: "Invalid ID", extensions: { code: "BAD_USER_INPUT", field: "id" } }],
        },
      };
      renderWithIntl(
        <MockedProvider mocks={[deleteMock]}>
          <UndoDeleteProvider>
            <MutationHarness />
          </UndoDeleteProvider>
        </MockedProvider>,
      );

      fireEvent.click(screen.getByTestId("card-delete-c-0"));
      await act(() => vi.advanceTimersByTimeAsync(5100));

      expect(screen.getByTestId("cards-delete-error")).toHaveTextContent(
        enMessages.Errors.notFound,
      );
      expect(screen.queryByText("Invalid ID")).not.toBeInTheDocument();
    } finally {
      vi.useRealTimers();
    }
  });

  it("shows the bulk-delete fallback banner when the mutation fails with a field-level error", async () => {
    const user = userEvent.setup();
    const deleteMock = {
      request: { query: DeleteCardsDocument, variables: { ids: ["c-0"] } },
      result: {
        errors: [{ message: "Invalid ids", extensions: { code: "BAD_USER_INPUT", field: "ids" } }],
      },
    };
    renderWithIntl(
      <MockedProvider mocks={[deleteMock]}>
        <UndoDeleteProvider>
          <MutationHarness />
        </UndoDeleteProvider>
      </MockedProvider>,
    );

    await user.click(screen.getByTestId("card-select-c-0"));
    await user.click(screen.getByTestId("cards-bulk-delete-button"));
    await user.click(screen.getByTestId("cards-bulk-confirm"));

    expect(await screen.findByTestId("cards-bulk-delete-error")).toHaveTextContent(
      "Could not delete the selected cards. Please try again.",
    );
    expect(screen.getByTestId("cards-bulk-action-bar")).toHaveTextContent("1 selected");
    expect(screen.queryByText("Invalid ids")).not.toBeInTheDocument();
  });

  it("shows the load-error banner when the list query fails with a field-level error", async () => {
    const queryMock = {
      request: { query: CardsByCardgroupConnectionDocument, variables: queryVariables },
      result: {
        errors: [
          {
            message: "Invalid cardgroup",
            extensions: { code: "BAD_USER_INPUT", field: "payload" },
          },
        ],
      },
    };
    renderWithIntl(
      <MockedProvider mocks={[queryMock]}>
        <QueryHarness />
      </MockedProvider>,
    );

    expect(await screen.findByTestId("cards-query-error")).toHaveTextContent(
      "Could not load cards. Please try again.",
    );
    expect(screen.queryByText("Invalid cardgroup")).not.toBeInTheDocument();
  });
});

async function submitDuplicate(delay = 0) {
  const createMock = {
    request: {
      query: CreateCardDocument,
      variables: { input: { cardgroupId: ownerId, front: "HELLO", back: "New answer" } },
    },
    result: {
      data: {
        createCard: {
          __typename: "CardDuplicateFrontError",
          message: "Already exists",
          existingCardId: "c-0",
          existingBack: "Old answer",
        },
      },
    },
  };
  const updateMock = {
    delay,
    request: { query: UpdateCardDocument, variables: { id: "c-0", input: { back: "New answer" } } },
    result: {
      data: {
        updateCard: {
          __typename: "UpdateCardSuccess",
          card: {
            __typename: "Card",
            id: "c-0",
            cardgroupId: ownerId,
            front: "Hello",
            back: "New answer",
            userCardState: { __typename: "UserCardState", due: "2026-05-23T00:00:00Z", state: 0 },
          },
        },
      },
    },
  };
  renderWithIntl(
    <MockedProvider mocks={[createMock, updateMock]}>
      <UndoDeleteProvider>
        <MutationHarness />
      </UndoDeleteProvider>
    </MockedProvider>,
  );

  const user = userEvent.setup();
  await user.click(screen.getByRole("button", { name: "Add card" }));
  await user.type(screen.getByRole("textbox", { name: /front/i }), "HELLO");
  await user.type(screen.getByRole("textbox", { name: /back/i }), "New answer");
  await user.click(screen.getByRole("button", { name: "Add" }));
  expect(await screen.findByRole("alertdialog")).toHaveTextContent("Old answer");
  return user;
}

describe("<CardListScreen> duplicate overwrite", () => {
  it("updates only the existing back and clears the form while leaving the sheet open", async () => {
    const user = await submitDuplicate();

    await user.click(screen.getByRole("button", { name: "Overwrite" }));

    await waitFor(() => {
      expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument();
      expect(screen.getByRole("textbox", { name: /front/i })).toHaveValue("");
      expect(screen.getByRole("textbox", { name: /back/i })).toHaveValue("");
    });
    expect(screen.getByRole("heading", { name: "Add card" })).toBeInTheDocument();
  });

  it("preserves the mobile drawer when the confirmation is canceled", async () => {
    vi.stubGlobal("innerWidth", 375);
    try {
      const user = await submitDuplicate();

      await user.click(screen.getByRole("button", { name: "Cancel" }));

      expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument();
      expect(screen.getByRole("textbox", { name: /front/i })).toHaveValue("HELLO");
      expect(screen.getByRole("textbox", { name: /back/i })).toHaveValue("New answer");
    } finally {
      vi.unstubAllGlobals();
    }
  });

  it("disables confirmation while the update is pending", async () => {
    const user = await submitDuplicate(Infinity);

    await user.click(screen.getByRole("button", { name: "Overwrite" }));

    expect(await screen.findByRole("button", { name: "Overwriting…" })).toBeDisabled();
    expect(screen.getByRole("alertdialog")).toBeInTheDocument();
  });
});
