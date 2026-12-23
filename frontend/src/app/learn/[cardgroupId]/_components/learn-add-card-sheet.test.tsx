// @vitest-environment happy-dom
import type { MockedResponse } from "@apollo/client/testing";
import { MockedProvider } from "@apollo/client/testing/react";
import { act, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { CreateCardDocument, UpdateCardDocument } from "@/generated/graphql";
import { FLAMINGO_EVENT, subscribeFlamingo } from "@/lib/events/flamingo-events";
import { renderWithIntl } from "@/test/render-with-intl";
import { LearnAddCardSheet } from "./learn-add-card-sheet";

const userCardState = (due: string, state: number) => ({
  __typename: "UserCardState" as const,
  due,
  state,
});

function dispatchAddCard(cardgroupId: string) {
  const event = new CustomEvent("flamingo:add-card", {
    cancelable: true,
    detail: { cardgroupId },
  });
  act(() => {
    window.dispatchEvent(event);
  });
  return event;
}

afterEach(() => {
  vi.restoreAllMocks();
});

describe("<LearnAddCardSheet>", () => {
  it("opens the add-card drawer when the event targets this cardgroup", async () => {
    renderWithIntl(
      <MockedProvider mocks={[]}>
        <LearnAddCardSheet cardgroupId="cg-1" />
      </MockedProvider>,
    );

    const event = dispatchAddCard("cg-1");

    expect(event.defaultPrevented).toBe(true);
    expect(await screen.findByRole("textbox", { name: /front/i })).toBeInTheDocument();
    expect(screen.getByRole("textbox", { name: /back/i })).toBeInTheDocument();
  });

  it("ignores an add-card event for a different cardgroup", () => {
    renderWithIntl(
      <MockedProvider mocks={[]}>
        <LearnAddCardSheet cardgroupId="cg-1" />
      </MockedProvider>,
    );

    const event = dispatchAddCard("cg-2");

    expect(event.defaultPrevented).toBe(false);
    expect(screen.queryByRole("textbox", { name: /front/i })).toBeNull();
  });

  async function submitCard() {
    const user = userEvent.setup();
    const createMock = {
      request: {
        query: CreateCardDocument,
        variables: { input: { cardgroupId: "cg-1", front: "Hello", back: "World" } },
      },
      result: {
        data: {
          createCard: {
            __typename: "CreateCardSuccess" as const,
            card: {
              __typename: "Card" as const,
              id: "card-new",
              front: "Hello",
              back: "World",
              userCardState: userCardState("2026-05-23T00:00:00Z", 0),
              cardgroupId: "cg-1",
            },
          },
        },
      },
    };

    renderWithIntl(
      <MockedProvider mocks={[createMock]}>
        <LearnAddCardSheet cardgroupId="cg-1" />
      </MockedProvider>,
    );

    dispatchAddCard("cg-1");

    await user.type(await screen.findByRole("textbox", { name: /front/i }), "Hello");
    await user.type(screen.getByRole("textbox", { name: /back/i }), "World");
    await user.click(screen.getByRole("button", { name: /^add$/i }));
  }

  it("announces a created card on the event bus", async () => {
    const listener = vi.fn();
    const unsubscribe = subscribeFlamingo(FLAMINGO_EVENT.cardAdded, listener);
    try {
      await submitCard();
      await waitFor(() => expect(listener).toHaveBeenCalledTimes(1));
      expect(listener).toHaveBeenCalledWith({ cardgroupId: "cg-1" }, expect.any(CustomEvent));
    } finally {
      unsubscribe();
    }
  });

  it("creates a card and closes the drawer on success", async () => {
    await submitCard();
    await waitFor(() => {
      expect(screen.queryByRole("textbox", { name: /front/i })).toBeNull();
    });
  });
});

async function submitDuplicate(delay?: number) {
  const mocks: MockedResponse[] = [
    {
      request: {
        query: CreateCardDocument,
        variables: { input: { cardgroupId: "cg-1", front: "Hello", back: "New answer" } },
      },
      result: {
        data: {
          createCard: {
            __typename: "CardDuplicateFrontError",
            message: "Already exists",
            existingCardId: "card-existing",
            existingBack: "Old answer",
          },
        },
      },
    },
  ];
  if (delay !== undefined) {
    mocks.push({
      delay,
      request: {
        query: UpdateCardDocument,
        variables: { id: "card-existing", input: { back: "New answer" } },
      },
      result: {
        data: {
          updateCard: {
            __typename: "UpdateCardSuccess",
            card: {
              __typename: "Card",
              id: "card-existing",
              front: "Hello",
              back: "New answer",
              userCardState: userCardState("2026-05-23T00:00:00Z", 0),
              cardgroupId: "cg-1",
            },
          },
        },
      },
    });
  }

  renderWithIntl(
    <MockedProvider mocks={mocks}>
      <LearnAddCardSheet cardgroupId="cg-1" />
    </MockedProvider>,
  );
  dispatchAddCard("cg-1");

  const user = userEvent.setup();
  await user.type(await screen.findByRole("textbox", { name: /front/i }), "Hello");
  await user.type(screen.getByRole("textbox", { name: /back/i }), "New answer");
  await user.click(screen.getByRole("button", { name: "Add" }));
  expect(await screen.findByRole("alertdialog")).toHaveTextContent("Old answer");
  return user;
}

describe("<LearnAddCardSheet> duplicate overwrite", () => {
  it("does not announce when the back of a duplicate is overwritten", async () => {
    const listener = vi.fn();
    const unsubscribe = subscribeFlamingo(FLAMINGO_EVENT.cardAdded, listener);
    try {
      const user = await submitDuplicate(0);
      await user.click(screen.getByRole("button", { name: "Overwrite" }));
      await waitFor(() => expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument());
      expect(listener).not.toHaveBeenCalled();
    } finally {
      unsubscribe();
    }
  });

  it("closes the drawer after a successful overwrite", async () => {
    const user = await submitDuplicate(0);
    const front = screen.getByLabelText(/front/i);

    await user.click(screen.getByRole("button", { name: "Overwrite" }));

    await waitFor(() => {
      expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument();
      expect(front).not.toBeInTheDocument();
    });
  });

  it("keeps the drawer and its inputs on cancel", async () => {
    const user = await submitDuplicate();

    await user.click(screen.getByRole("button", { name: "Cancel" }));

    expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument();
    expect(screen.getByRole("textbox", { name: /front/i })).toHaveValue("Hello");
    expect(screen.getByRole("textbox", { name: /back/i })).toHaveValue("New answer");
  });

  it("disables confirmation while the update is pending", async () => {
    const user = await submitDuplicate(Infinity);

    await user.click(screen.getByRole("button", { name: "Overwrite" }));

    expect(await screen.findByRole("button", { name: "Overwriting…" })).toBeDisabled();
    expect(screen.getByRole("alertdialog")).toBeInTheDocument();
  });
});
