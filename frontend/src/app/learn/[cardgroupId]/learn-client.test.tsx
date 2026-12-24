// @vitest-environment happy-dom
import { MockedProvider } from "@apollo/client/testing/react";
import { act, fireEvent, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { GraphQLError } from "graphql";
import { type RefObject, useImperativeHandle, useRef } from "react";
import { toast } from "sonner";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { CefrBadge } from "@/components/learn/cefr-badge";
import { CardContent, type SwipeCardData } from "@/components/learn/swipe-card";
import type { SwipeCardStackHandle } from "@/components/learn/swipe-card-stack";
import type { LearnDisplayMode, NonEmptyCards } from "@/components/learn/types";
import {
  HandleSwipeDocument,
  type HandleSwipeMutationVariables,
  LearnNextDueCardsDocument,
  SetLastViewedCardgroupDocument,
} from "@/generated/graphql";
import { dispatchFlamingo, FLAMINGO_EVENT } from "@/lib/events/flamingo-events";
import { renderWithIntl } from "@/test/render-with-intl";
import {
  type ApolloMockLeakSpyResult,
  installApolloMockLeakSpy,
} from "../../../../__tests__/utils/mock-apollo-paginated";
import enMessages from "../../../../messages/en.json";
import jaMessages from "../../../../messages/ja.json";
import { LEARN_PAGE_LIMIT } from "../queries";
import { LearnClient } from "./learn-client";

// Pinned on purpose: changing a threshold must fail these tests.
const PREFETCH_THRESHOLD = 5;

// React 19 passes refs as ordinary props.
type SwipeCardStackOnCardSwiped = Parameters<
  typeof import("@/components/learn/swipe-card-stack")["SwipeCardStack"]
>[0]["onCardSwiped"];

const capturedOnCardSwiped: SwipeCardStackOnCardSwiped[] = [];
const capturedCardSnapshots: SwipeCardData[][] = [];
const capturedDisplayModes: Array<LearnDisplayMode | undefined> = [];

vi.mock("sonner", () => ({ toast: vi.fn() }));

vi.mock("@/components/learn/swipe-card-stack", () => ({
  SwipeCardStack: (props: {
    cards: NonEmptyCards<SwipeCardData>;
    displayMode: LearnDisplayMode;
    onCardSwiped: SwipeCardStackOnCardSwiped;
    ref?: RefObject<SwipeCardStackHandle | null>;
  }) => {
    capturedOnCardSwiped.push(props.onCardSwiped);
    capturedCardSnapshots.push([...props.cards]);
    capturedDisplayModes.push(props.displayMode);

    const activeCardRef = useRef(props.cards[0]);
    activeCardRef.current = props.cards[0];

    useImperativeHandle(props.ref, () => ({
      triggerSwipe: (direction: "left" | "right" | "down") => {
        props.onCardSwiped(activeCardRef.current, direction);
      },
    }));

    const activeCard = props.cards[0];
    // Keep the badge outside the flip rotator so revealing the card cannot duplicate it.
    return (
      <>
        <CardContent card={activeCard} revealed={props.displayMode === "ALWAYS_VISIBLE"} />
        <CefrBadge level={activeCard.cefrLevel} />
      </>
    );
  },
}));

vi.mock("@/components/learn/learn-action-bar", () => ({
  LearnActionBar: (props: { onRate: (d: "left" | "down" | "right") => void }) => {
    return (
      <div data-testid="learn-action-bar">
        <button type="button" onClick={() => props.onRate("left")}>
          Rate as Again
        </button>
        <button type="button" onClick={() => props.onRate("down")}>
          Rate as Hard
        </button>
        <button type="button" onClick={() => props.onRate("right")}>
          Rate as Easy
        </button>
      </div>
    );
  },
}));

vi.mock("./practice-client", () => ({
  PracticeClient: (props: { cardgroupId: string }) => (
    <div data-testid="practice-client">Practice mode for {props.cardgroupId}</div>
  ),
}));

// Restore spies in reverse order and forward warnings so nested spies cannot hide mock leaks.
let leakSpy: ApolloMockLeakSpyResult;

beforeEach(() => {
  vi.mocked(toast).mockClear();
  vi.useRealTimers();
  leakSpy = installApolloMockLeakSpy({
    operationNames: ["HandleSwipe", "SetLastViewedCardgroup", "LearnNextDueCards"],
  });
  capturedOnCardSwiped.length = 0;
  capturedCardSnapshots.length = 0;
  capturedDisplayModes.length = 0;
});

afterEach(() => {
  vi.useRealTimers();
  leakSpy.assertNoLeaks();
  leakSpy.teardown();
});

const CG_ID = "cg-1";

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
  cefrLevel: null,
  userCardState: userCardState("2026-04-30T00:00:00Z", 0),
  cardgroupId: CG_ID,
};

const CARD_2 = {
  __typename: "Card" as const,
  id: "c-2",
  front: "Bye",
  back: "Adios",
  cefrLevel: null,
  userCardState: userCardState("2026-04-30T00:00:00Z", 0),
  cardgroupId: CG_ID,
};

// MockedProvider consumes each mock once, and queue changes can trigger repeated prefetches.
function makeDefaultPrefetchMocks(count = 5) {
  return Array.from({ length: count }, () => ({
    request: {
      query: LearnNextDueCardsDocument,
      variables: { cardgroupId: CG_ID, limit: LEARN_PAGE_LIMIT },
    },
    result: { data: { learnNextDueCards: [], me: null } },
  }));
}

function makeDefaultPersistMock() {
  return {
    request: { query: SetLastViewedCardgroupDocument, variables: { cardgroupId: CG_ID } },
    result: {
      data: {
        setLastViewedCardgroup: {
          __typename: "SetLastViewedCardgroupSuccess" as const,
          user: {
            __typename: "User" as const,
            id: "u-default",
            lastViewedCardgroup: { __typename: "Cardgroup" as const, id: CG_ID },
          },
        },
      },
    },
  };
}

type RenderLearnClientOptions = {
  // Default mocks would hide unexpected prefetches from the leak spy.
  skipDefaultPrefetchMocks?: boolean;
  displayMode?: LearnDisplayMode;
  intl?: { locale: "en" | "ja"; messages: typeof enMessages };
};

function renderLearnClient(
  mocks: unknown[],
  initialCards = [CARD_1],
  options: RenderLearnClientOptions = {},
) {
  const mergedMocks = options.skipDefaultPrefetchMocks
    ? [...mocks, makeDefaultPersistMock()]
    : [...mocks, makeDefaultPersistMock(), ...makeDefaultPrefetchMocks()];
  renderWithIntl(
    <MockedProvider mocks={mergedMocks as never}>
      <LearnClient
        cardgroupId={CG_ID}
        initialCards={initialCards}
        // Keep the back visible so unrelated tests can skip the reveal step.
        displayMode={options.displayMode ?? "ALWAYS_VISIBLE"}
      />
    </MockedProvider>,
    options.intl,
  );
}

function makeSwipeMock(rating: 1 | 2 | 4, counted = true) {
  let called = false;
  return {
    mock: {
      request: {
        query: HandleSwipeDocument,
        variables: { input: { cardId: CARD_1.id, cardgroupId: CG_ID, rating } },
      },
      result: () => {
        called = true;
        return {
          data: {
            handleSwipe: { __typename: "HandleSwipeSuccess" as const, counted },
          },
        };
      },
    },
    wasCalled: () => called,
  };
}

describe("<LearnClient>", () => {
  it("shows a brief notice when a rating was not counted", async () => {
    renderLearnClient([makeSwipeMock(4, false).mock]);
    await userEvent.click(screen.getByRole("button", { name: "Rate as Easy" }));
    await waitFor(() => expect(toast).toHaveBeenCalledTimes(1));
    expect(toast).toHaveBeenCalledWith(enMessages.Learn.ratingNotCounted, {
      id: "learn-rating-not-counted",
    });
  });

  it("shows no notice for a counted rating", async () => {
    renderLearnClient([makeSwipeMock(4).mock]);
    await userEvent.click(screen.getByRole("button", { name: "Rate as Easy" }));
    await screen.findByText(enMessages.Learn.completeHeading);
    expect(toast).not.toHaveBeenCalled();
  });

  it("renders the not-counted notice in the active locale", async () => {
    renderLearnClient([makeSwipeMock(4, false).mock], [CARD_1], {
      intl: { locale: "ja", messages: jaMessages },
    });
    await userEvent.click(screen.getByRole("button", { name: "Rate as Easy" }));
    await waitFor(() => {
      expect(toast).toHaveBeenCalledWith(jaMessages.Learn.ratingNotCounted, {
        id: "learn-rating-not-counted",
      });
    });
  });

  it("forwards ALWAYS_VISIBLE display mode to SwipeCardStack and shows the back immediately", () => {
    renderLearnClient([], [CARD_1], { displayMode: "ALWAYS_VISIBLE" });

    expect(capturedDisplayModes.at(-1)).toBe("ALWAYS_VISIBLE");
    expect(screen.getByText("Hola")).toBeInTheDocument();
  });

  it("forwards FLIP_TO_REVEAL display mode to SwipeCardStack and keeps the back hidden", () => {
    renderLearnClient([], [CARD_1], { displayMode: "FLIP_TO_REVEAL" });

    expect(capturedDisplayModes.at(-1)).toBe("FLIP_TO_REVEAL");
    expect(screen.queryByText("Hola")).not.toBeInTheDocument();
  });

  it.each([
    ["Rate as Again", 1],
    ["Rate as Hard", 2],
    ["Rate as Easy", 4],
  ] as const)("maps %s to rating %d", async (label, rating) => {
    const user = userEvent.setup();
    const swipe = makeSwipeMock(rating);
    renderLearnClient([swipe.mock]);

    await user.click(screen.getByRole("button", { name: label }));

    await waitFor(() => {
      expect(swipe.wasCalled()).toBe(true);
    });
  });

  it("advances the queue via optimistic delete; server response does not replace the queue", async () => {
    const user = userEvent.setup();
    const swipe = makeSwipeMock(4);
    renderLearnClient([swipe.mock], [CARD_1, CARD_2]);

    await user.click(screen.getByRole("button", { name: "Rate as Easy" }));

    expect(screen.queryByText("Hello")).not.toBeInTheDocument();

    await waitFor(() => {
      expect(screen.getByText("Bye")).toBeInTheDocument();
    });
    await waitFor(() => {
      expect(swipe.wasCalled()).toBe(true);
    });

    const latest = capturedCardSnapshots.at(-1);
    expect(latest).toBeDefined();
    expect(latest?.map((c) => c.id)).toEqual([CARD_2.id]);
  });

  it("queue order is stable across handleSwipe — same-due cards do not reshuffle on swipe", async () => {
    // Issue #229: FSRS rescoring can reorder cards with the same due date.
    const user = userEvent.setup();
    const cards = [
      CARD_1,
      { ...CARD_2, id: "c-2", front: "Card2" },
      { ...CARD_2, id: "c-3", front: "Card3" },
      { ...CARD_2, id: "c-4", front: "Card4" },
    ];
    const swipe = makeSwipeMock(4);
    renderLearnClient([swipe.mock], cards);

    await user.click(screen.getByRole("button", { name: "Rate as Easy" }));

    await waitFor(() => {
      expect(swipe.wasCalled()).toBe(true);
    });

    await waitFor(() => {
      const latest = capturedCardSnapshots.at(-1);
      expect(latest).toBeDefined();
      expect(latest?.map((c) => c.id)).toEqual(["c-2", "c-3", "c-4"]);
    });
  });

  it("shows the skeleton, not the caught-up screen, while completion is being checked", async () => {
    const user = userEvent.setup();
    const check = makePrefetchMock([], { delay: Infinity });
    renderLearnClient([makePrefetchMock([]).mock, makeSwipeMock(4).mock, check.mock], [CARD_1], {
      skipDefaultPrefetchMocks: true,
    });
    await user.click(screen.getByRole("button", { name: "Rate as Easy" }));
    expect(await screen.findByLabelText("Loading flashcards")).toHaveAttribute("aria-busy", "true");
    expect(screen.queryByRole("heading", { name: "Today's learning is complete" })).toBeNull();
  });

  const expiredResult = {
    errors: [new GraphQLError("expired", { extensions: { code: "UNAUTHENTICATED" } })],
  };

  it.each([
    { locale: "en", messages: enMessages },
    { locale: "ja", messages: jaMessages },
  ] as const)(
    "shows a sign-in link instead of Retry when a swipe fails as UNAUTHENTICATED ($locale)",
    async (intl) => {
      const { request } = makeSwipeMock(4).mock;
      renderLearnClient([{ request, result: expiredResult }], [CARD_1], { intl });
      await userEvent.setup().click(screen.getByRole("button", { name: "Rate as Easy" }));
      expect(await screen.findByTestId("learn-swipe-auth-error")).toHaveTextContent(
        intl.messages.Learn.sessionExpired,
      );
      expect(screen.getByRole("link", { name: intl.messages.Learn.signInAgain })).toHaveAttribute(
        "href",
        "/login",
      );
      expect(
        screen.queryByRole("button", { name: intl.messages.Common.retry }),
      ).not.toBeInTheDocument();
    },
  );

  it("shows a sign-in link when the completion check fails as UNAUTHENTICATED", async () => {
    const { request } = makePrefetchMock([]).mock;
    renderLearnClient([
      makePrefetchMock([]).mock,
      makeSwipeMock(4).mock,
      { request, result: expiredResult },
    ]);
    await userEvent.setup().click(screen.getByRole("button", { name: "Rate as Easy" }));
    expect(await screen.findByTestId("learn-check-auth-error")).toHaveTextContent(
      enMessages.Learn.sessionExpired,
    );
    expect(screen.getByRole("link", { name: enMessages.Learn.signInAgain })).toHaveAttribute(
      "href",
      "/login",
    );
    expect(screen.queryByRole("button", { name: enMessages.Common.retry })).not.toBeInTheDocument();
    expect(
      screen.queryByRole("link", { name: enMessages.Learn.backToCardgroups }),
    ).not.toBeInTheDocument();
  });

  it("serves a card added on the complete screen", async () => {
    renderLearnClient([makePrefetchMock([CARD_1]).mock], []);
    expect(
      screen.getByRole("heading", { name: "Today's learning is complete" }),
    ).toBeInTheDocument();
    act(() => {
      dispatchFlamingo(FLAMINGO_EVENT.cardAdded, { detail: { cardgroupId: CG_ID } });
    });
    expect(await screen.findByText(CARD_1.front)).toBeInTheDocument();
  });

  it("shows a retry banner when the completion check fails", async () => {
    const user = userEvent.setup();
    const { request } = makePrefetchMock([]).mock;
    renderLearnClient(
      [
        makePrefetchMock([]).mock,
        makeSwipeMock(4).mock,
        { request, error: new Error("offline") },
        makePrefetchMock([]).mock,
      ],
      [CARD_1],
      { skipDefaultPrefetchMocks: true },
    );
    await user.click(screen.getByRole("button", { name: "Rate as Easy" }));
    expect(await screen.findByRole("alert")).toHaveTextContent(enMessages.Errors.network);
    expect(screen.getByRole("link", { name: "Back to cardgroups" })).toHaveAttribute(
      "href",
      "/cardgroups",
    );
    await user.click(screen.getByRole("button", { name: enMessages.Common.retry }));
    expect(
      await screen.findByRole("heading", { name: "Today's learning is complete" }),
    ).toBeInTheDocument();
  });

  it("renders the caught-up state after the queue empties", async () => {
    const user = userEvent.setup();
    const swipe = makeSwipeMock(4);
    renderLearnClient([swipe.mock], [CARD_1]);

    await user.click(screen.getByRole("button", { name: "Rate as Easy" }));

    await waitFor(() => {
      expect(
        screen.getByRole("heading", { name: "Today's learning is complete" }),
      ).toBeInTheDocument();
    });
    expect(screen.getByRole("link", { name: "Back to cardgroups" })).toHaveAttribute(
      "href",
      "/cardgroups",
    );
  });

  it("rolls back the card and shows an error when handleSwipe fails", async () => {
    const user = userEvent.setup();
    const consoleErrorSpy = vi.spyOn(console, "error").mockImplementation(() => {});
    const mock = {
      request: {
        query: HandleSwipeDocument,
        variables: { input: { cardId: CARD_1.id, cardgroupId: CG_ID, rating: 1 } },
      },
      result: {
        errors: [new GraphQLError("bad swipe", { extensions: { code: "BAD_USER_INPUT" } })],
      },
    };
    renderLearnClient([mock], [CARD_1]);

    await user.click(screen.getByRole("button", { name: "Rate as Again" }));

    await waitFor(() => {
      expect(screen.getByText("Hello")).toBeInTheDocument();
      expect(screen.getByRole("alert")).toHaveTextContent(enMessages.Learn.swipeSaveFailed);
    });

    const errorCall = consoleErrorSpy.mock.calls.find(
      (call) => call[0] === "[LearnClient] handleSwipe rejected",
    );
    expect(errorCall).toBeDefined();
    const payload = errorCall?.[1];
    expect(payload).toMatchObject({
      cardId: expect.any(String),
      cardgroupId: CG_ID,
      name: expect.any(String),
    });
    expect(payload).not.toHaveProperty("message");

    consoleErrorSpy.mockRestore();
  });

  it("renders the swipe-failure banner in the active locale", async () => {
    const user = userEvent.setup();
    const consoleErrorSpy = vi.spyOn(console, "error").mockImplementation(() => {});
    const mock = {
      request: {
        query: HandleSwipeDocument,
        variables: { input: { cardId: CARD_1.id, cardgroupId: CG_ID, rating: 1 } },
      },
      result: {
        errors: [new GraphQLError("bad swipe", { extensions: { code: "BAD_USER_INPUT" } })],
      },
    };
    renderLearnClient([mock], [CARD_1], { intl: { locale: "ja", messages: jaMessages } });

    await user.click(screen.getByRole("button", { name: "Rate as Again" }));

    await waitFor(() => {
      expect(screen.getByRole("alert")).toHaveTextContent(jaMessages.Learn.swipeSaveFailed);
    });

    consoleErrorSpy.mockRestore();
  });

  describe("swipe retry", () => {
    let consoleErrorSpy: ReturnType<typeof vi.spyOn>;

    beforeEach(() => {
      consoleErrorSpy = vi.spyOn(console, "error").mockImplementation(() => {});
    });

    afterEach(() => {
      consoleErrorSpy.mockRestore();
    });

    it("retries with the original rating when Retry is pressed on the same learn day", async () => {
      const user = userEvent.setup();
      vi.useFakeTimers({ shouldAdvanceTime: true });
      vi.setSystemTime(new Date("2026-07-20T23:58:00.000Z"));

      const capturedVariables: HandleSwipeMutationVariables[] = [];
      const captureVariables = (variables: HandleSwipeMutationVariables) => {
        capturedVariables.push(variables);
        return true;
      };
      const failedMock = {
        request: {
          query: HandleSwipeDocument,
          variables: captureVariables,
        },
        error: new Error("network failure"),
      };
      const successMock = {
        request: {
          query: HandleSwipeDocument,
          variables: captureVariables,
        },
        result: {
          data: {
            handleSwipe: { __typename: "HandleSwipeSuccess" as const, counted: true },
          },
        },
      };
      renderLearnClient([failedMock, successMock], [CARD_1, CARD_2]);

      await user.click(screen.getByRole("button", { name: "Rate as Hard" }));
      const retryButton = await screen.findByRole("button", { name: enMessages.Common.retry });
      vi.setSystemTime(new Date("2026-07-20T23:59:59.999Z"));
      fireEvent.click(retryButton);

      await waitFor(() => {
        expect(capturedVariables).toHaveLength(2);
      });
      expect(capturedVariables[0]?.input.rating).toBe(2);
      expect(capturedVariables[1]?.input.rating).toBe(capturedVariables[0]?.input.rating);
    });

    const failedAgainMock = {
      request: {
        query: HandleSwipeDocument,
        variables: { input: { cardId: CARD_1.id, cardgroupId: CG_ID, rating: 1 } },
      },
      error: new Error("network failure"),
    };

    async function clickRetryAfterRollover(user: ReturnType<typeof userEvent.setup>) {
      await user.click(screen.getByRole("button", { name: "Rate as Again" }));
      const retryButton = await screen.findByRole("button", { name: enMessages.Common.retry });
      vi.setSystemTime(new Date("2026-07-21T00:00:00.001Z"));
      fireEvent.click(retryButton);
    }

    it("discards the failed swipe when Retry is pressed after the 00:00Z rollover", async () => {
      const user = userEvent.setup();
      vi.useFakeTimers({ shouldAdvanceTime: true });
      vi.setSystemTime(new Date("2026-07-20T23:59:00.000Z"));
      renderLearnClient([failedAgainMock], [CARD_1, CARD_2]);

      await clickRetryAfterRollover(user);

      expect(screen.getByRole("alert")).toHaveTextContent(enMessages.LearnSwipeRetry.expired);
      expect(
        screen.queryByRole("button", { name: enMessages.Common.retry }),
      ).not.toBeInTheDocument();
      expect(screen.getByText("Hello")).toBeInTheDocument();
    });

    it("a new swipe after the rollover clears the expired retry state", async () => {
      const user = userEvent.setup();
      vi.useFakeTimers({ shouldAdvanceTime: true });
      vi.setSystemTime(new Date("2026-07-20T23:59:00.000Z"));
      const recordSwipe = vi.fn(() => ({
        data: { handleSwipe: { __typename: "HandleSwipeSuccess" as const, counted: true } },
      }));
      const successMock = {
        request: {
          query: HandleSwipeDocument,
          variables: { input: { cardId: CARD_1.id, cardgroupId: CG_ID, rating: 4 } },
        },
        result: recordSwipe,
      };
      renderLearnClient([failedAgainMock, successMock], [CARD_1, CARD_2]);

      await clickRetryAfterRollover(user);
      expect(screen.getByRole("alert")).toHaveTextContent(enMessages.LearnSwipeRetry.expired);

      await user.click(screen.getByRole("button", { name: "Rate as Easy" }));

      await waitFor(() => expect(recordSwipe).toHaveBeenCalledTimes(1));
      expect(screen.queryByRole("alert")).not.toBeInTheDocument();
      expect(
        screen.queryByRole("button", { name: enMessages.Common.retry }),
      ).not.toBeInTheDocument();
      expect(screen.getByText("Bye")).toBeInTheDocument();
    });

    it("shows Retry only after a failure and removes it after a successful retry", async () => {
      const user = userEvent.setup();
      const request = {
        query: HandleSwipeDocument,
        variables: { input: { cardId: CARD_1.id, cardgroupId: CG_ID, rating: 1 } },
      };
      const failedMock = {
        request,
        error: new Error("network failure"),
      };
      const successMock = {
        request,
        result: {
          data: {
            handleSwipe: { __typename: "HandleSwipeSuccess" as const, counted: true },
          },
        },
      };
      renderLearnClient([failedMock, successMock], [CARD_1, CARD_2]);

      expect(
        screen.queryByRole("button", { name: enMessages.Common.retry }),
      ).not.toBeInTheDocument();

      await user.click(screen.getByRole("button", { name: "Rate as Again" }));
      const retryButton = await screen.findByRole("button", { name: enMessages.Common.retry });
      expect(screen.getByRole("alert")).toHaveTextContent(enMessages.Learn.swipeSaveFailed);

      await user.click(retryButton);

      await waitFor(() => {
        expect(screen.queryByRole("alert")).not.toBeInTheDocument();
        expect(
          screen.queryByRole("button", { name: enMessages.Common.retry }),
        ).not.toBeInTheDocument();
        expect(screen.queryByText("Hello")).not.toBeInTheDocument();
        expect(screen.getByText("Bye")).toBeInTheDocument();
      });
    });

    it("clears a pending failure when a new card is swiped", async () => {
      const user = userEvent.setup();
      const failedMock = {
        request: {
          query: HandleSwipeDocument,
          variables: { input: { cardId: CARD_1.id, cardgroupId: CG_ID, rating: 1 } },
        },
        error: new Error("network failure"),
      };
      const successMock = {
        request: {
          query: HandleSwipeDocument,
          variables: { input: { cardId: CARD_2.id, cardgroupId: CG_ID, rating: 4 } },
        },
        result: {
          data: {
            handleSwipe: { __typename: "HandleSwipeSuccess" as const, counted: true },
          },
        },
      };
      renderLearnClient([failedMock, successMock], [CARD_1, CARD_2]);

      await user.click(screen.getByRole("button", { name: "Rate as Again" }));
      await screen.findByRole("button", { name: enMessages.Common.retry });

      const onCardSwiped = capturedOnCardSwiped.at(-1);
      expect(onCardSwiped).toBeDefined();
      await act(async () => {
        await onCardSwiped?.(CARD_2, "right");
      });

      await waitFor(() => {
        expect(screen.queryByRole("alert")).not.toBeInTheDocument();
        expect(
          screen.queryByRole("button", { name: enMessages.Common.retry }),
        ).not.toBeInTheDocument();
        expect(screen.getByText("Hello")).toBeInTheDocument();
        expect(screen.queryByText("Bye")).not.toBeInTheDocument();
      });
    });
  });

  describe("handleSwipe resolved-without-data branch", () => {
    let consoleWarnSpy: ReturnType<typeof vi.spyOn>;

    beforeEach(() => {
      consoleWarnSpy = vi.spyOn(console, "warn");
    });

    afterEach(() => {
      consoleWarnSpy.mockRestore();
    });

    it("InputValidationError union variant — emits console.warn, advances optimistic queue, shows no banner", async () => {
      const user = userEvent.setup();
      const mock = {
        request: {
          query: HandleSwipeDocument,
          variables: { input: { cardId: CARD_1.id, cardgroupId: CG_ID, rating: 4 } },
        },
        result: {
          data: {
            handleSwipe: {
              __typename: "InputValidationError" as const,
              field: "cardId",
              message: "card not found",
            },
          },
        },
      };

      renderLearnClient([mock], [CARD_1, CARD_2]);

      await user.click(screen.getByRole("button", { name: "Rate as Easy" }));

      // Server messages may echo user-authored content.
      await waitFor(() => {
        expect(consoleWarnSpy).toHaveBeenCalledWith(
          "[LearnClient] handleSwipe InputValidationError",
          expect.objectContaining({
            cardId: CARD_1.id,
            cardgroupId: CG_ID,
            field: "cardId",
          }),
        );
      });

      const warnCall = consoleWarnSpy.mock.calls.find(
        (call: unknown[]) => call[0] === "[LearnClient] handleSwipe InputValidationError",
      );
      expect(warnCall).toBeDefined();
      expect(warnCall?.[1]).not.toHaveProperty("message");

      expect(screen.queryByRole("alert")).not.toBeInTheDocument();
      expect(
        screen.queryByRole("button", { name: enMessages.Common.retry }),
      ).not.toBeInTheDocument();

      await waitFor(() => {
        expect(screen.getByText("Bye")).toBeInTheDocument();
      });
      expect(screen.queryByText("Hello")).not.toBeInTheDocument();
    });

    it("emits a console.warn with cardId and cardgroupId when handleSwipe resolves with null data", async () => {
      const user = userEvent.setup();
      const mock = {
        request: {
          query: HandleSwipeDocument,
          variables: { input: { cardId: CARD_1.id, cardgroupId: CG_ID, rating: 4 } },
        },
        result: {
          data: {
            handleSwipe: null,
          },
        },
      };
      renderLearnClient([mock], [CARD_1]);

      await user.click(screen.getByRole("button", { name: "Rate as Easy" }));

      await waitFor(() => {
        expect(consoleWarnSpy).toHaveBeenCalledWith(
          "[LearnClient] handleSwipe unexpected payload",
          expect.objectContaining({
            typename: null,
            cardId: expect.any(String),
            cardgroupId: CG_ID,
          }),
        );
      });
    });
  });

  it("renders the caught-up state when the initial due queue is empty", () => {
    renderLearnClient([], []);

    expect(
      screen.getByRole("heading", { name: "Today's learning is complete" }),
    ).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Back to cardgroups" })).toHaveAttribute(
      "href",
      "/cardgroups",
    );
  });

  it("renders the CefrBadge for a card whose cefrLevel is non-null (end-to-end)", async () => {
    // The helper infers a null-only cefrLevel from its default card.
    renderWithIntl(
      <MockedProvider mocks={[makeDefaultPersistMock(), ...makeDefaultPrefetchMocks()]}>
        <LearnClient
          cardgroupId={CG_ID}
          initialCards={[
            {
              __typename: "Card",
              id: "c-1",
              front: "Hello",
              back: "Hola",
              cefrLevel: "B1",
              userCardState: userCardState("2026-04-30T00:00:00Z", 0),
              cardgroupId: CG_ID,
            },
          ]}
          displayMode="FLIP_TO_REVEAL"
        />
      </MockedProvider>,
    );

    expect(screen.getByLabelText("CEFR level B1")).toBeInTheDocument();
  });
});

it("records the route cardgroup once when LearnClient mounts", async () => {
  const persistMock = makeDefaultPersistMock();
  const mutationCalled = vi.fn(() => persistMock.result);
  renderWithIntl(
    <MockedProvider mocks={[{ ...persistMock, result: mutationCalled }]}>
      <LearnClient cardgroupId={CG_ID} initialCards={[]} displayMode="FLIP_TO_REVEAL" />
    </MockedProvider>,
  );

  await waitFor(() => {
    expect(mutationCalled).toHaveBeenCalledExactlyOnceWith({ cardgroupId: CG_ID });
  });
});

describe("<LearnClient> LearnActionBar integration", () => {
  it("renders LearnActionBar when cards exist", () => {
    renderLearnClient([]);
    expect(screen.getByTestId("learn-action-bar")).toBeInTheDocument();
  });

  it("removes LearnActionBar when the session queue empties", async () => {
    const user = userEvent.setup();
    const swipe = makeSwipeMock(4);
    renderLearnClient([swipe.mock]);

    expect(screen.getByTestId("learn-action-bar")).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: "Rate as Easy" }));

    await waitFor(() => {
      expect(screen.queryByTestId("learn-action-bar")).not.toBeInTheDocument();
    });
  });

  it("does not render rating buttons once the caught-up state is reached", async () => {
    const user = userEvent.setup();
    const swipe = makeSwipeMock(4);
    renderLearnClient([swipe.mock], [CARD_1]);

    await user.click(screen.getByRole("button", { name: "Rate as Easy" }));

    await waitFor(() => {
      expect(
        screen.getByRole("heading", { name: "Today's learning is complete" }),
      ).toBeInTheDocument();
    });
    expect(screen.queryByRole("button", { name: "Rate as Easy" })).not.toBeInTheDocument();
  });
});

describe("<LearnClient> practice mode phase switch", () => {
  it("shows a Study again button on the caught-up screen when the queue starts empty", () => {
    renderLearnClient([], []);

    expect(
      screen.getByRole("heading", { name: "Today's learning is complete" }),
    ).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Study again" })).toBeInTheDocument();
    expect(screen.queryByTestId("practice-client")).not.toBeInTheDocument();
  });

  it("renders PracticeClient with the cardgroupId after clicking Study again", async () => {
    const user = userEvent.setup();
    renderLearnClient([], []);

    await user.click(screen.getByRole("button", { name: "Study again" }));

    expect(screen.getByTestId("practice-client")).toHaveTextContent(`Practice mode for ${CG_ID}`);
    expect(
      screen.queryByRole("heading", { name: "Today's learning is complete" }),
    ).not.toBeInTheDocument();
  });
});

describe("<LearnClient> onSwipe identity stability", () => {
  it("passes the same onCardSwiped reference to SwipeCardStack after a swipe re-renders the parent", async () => {
    const swipeMock = {
      request: {
        query: HandleSwipeDocument,
        variables: { input: { cardId: CARD_1.id, cardgroupId: CG_ID, rating: 4 } },
      },
      result: {
        data: {
          handleSwipe: { __typename: "HandleSwipeSuccess" as const, counted: true },
        },
      },
    };

    renderWithIntl(
      <MockedProvider mocks={[swipeMock, makeDefaultPersistMock(), ...makeDefaultPrefetchMocks()]}>
        <LearnClient
          cardgroupId={CG_ID}
          initialCards={[CARD_1, CARD_2]}
          displayMode="FLIP_TO_REVEAL"
        />
      </MockedProvider>,
    );

    expect(capturedOnCardSwiped.length).toBeGreaterThanOrEqual(1);
    const firstRef = capturedOnCardSwiped[0] as SwipeCardStackOnCardSwiped;

    await act(async () => {
      await firstRef(CARD_1, "right");
    });

    await waitFor(() => {
      expect(capturedOnCardSwiped.length).toBeGreaterThanOrEqual(2);
    });

    const secondRef = capturedOnCardSwiped[capturedOnCardSwiped.length - 1];

    expect(Object.is(firstRef, secondRef)).toBe(true);
  });
});

function makeQueue(n: number, idPrefix = "q") {
  return Array.from({ length: n }, (_, i) => ({
    __typename: "Card" as const,
    id: `${idPrefix}-${i + 1}`,
    front: `Front ${i + 1}`,
    back: `Back ${i + 1}`,
    cefrLevel: null,
    userCardState: userCardState("2026-04-30T00:00:00Z", 0),
    cardgroupId: CG_ID,
  }));
}

type PrefetchCard = ReturnType<typeof makeQueue>[number];

function makePrefetchMock(cards: PrefetchCard[], opts?: { delay?: number; cardgroupId?: string }) {
  let calls = 0;
  const mock: {
    request: { query: typeof LearnNextDueCardsDocument; variables: object };
    result: () => { data: { learnNextDueCards: PrefetchCard[]; me: null } };
    delay?: number;
  } = {
    request: {
      query: LearnNextDueCardsDocument,
      variables: { cardgroupId: opts?.cardgroupId ?? CG_ID, limit: LEARN_PAGE_LIMIT },
    },
    result: () => {
      calls += 1;
      return { data: { learnNextDueCards: cards, me: null } };
    },
  };
  if (opts?.delay !== undefined) {
    mock.delay = opts.delay;
  }
  return { mock, callCount: () => calls };
}

// The optimistic queue update can render before the mutation settles.
function makeSwipeSuccessMock(cardId: string) {
  let called = false;
  return {
    mock: {
      request: {
        query: HandleSwipeDocument,
        variables: { input: { cardId, cardgroupId: CG_ID, rating: 4 } },
      },
      result: () => {
        called = true;
        return {
          data: {
            handleSwipe: { __typename: "HandleSwipeSuccess" as const, counted: true },
          },
        };
      },
    },
    wasCalled: () => called,
  };
}

describe("<LearnClient> queue prefetch", () => {
  it("fires prefetch query once when initial queue is at threshold", async () => {
    const initial = makeQueue(PREFETCH_THRESHOLD);
    const incoming = makeQueue(2, "p");
    const prefetch = makePrefetchMock(incoming);

    renderLearnClient([prefetch.mock], initial, { skipDefaultPrefetchMocks: true });

    await waitFor(() => {
      expect(prefetch.callCount()).toBe(1);
    });
    await waitFor(() => {
      expect(screen.getByText("Front 1")).toBeInTheDocument();
    });
  });

  it("does not double-fire while a prefetch is in flight", async () => {
    const initial = makeQueue(PREFETCH_THRESHOLD);
    const incoming = makeQueue(0, "p");
    // The effect must run again while the first prefetch is still pending.
    const prefetch = makePrefetchMock(incoming, { delay: 50 });
    const swipe = {
      request: {
        query: HandleSwipeDocument,
        variables: { input: { cardId: "q-1", cardgroupId: CG_ID, rating: 4 } },
      },
      result: {
        data: {
          handleSwipe: { __typename: "HandleSwipeSuccess" as const, counted: true },
        },
      },
    };

    const user = userEvent.setup();
    renderLearnClient([prefetch.mock, swipe], initial, { skipDefaultPrefetchMocks: true });

    await user.click(screen.getByRole("button", { name: "Rate as Easy" }));

    await waitFor(
      () => {
        expect(prefetch.callCount()).toBe(1);
      },
      { timeout: 1000 },
    );
  });

  it("dedups prefetched cards against the existing queue by id", async () => {
    const initial = makeQueue(PREFETCH_THRESHOLD);
    const duplicate = initial[2] as PrefetchCard;
    const freshCard: PrefetchCard = {
      __typename: "Card" as const,
      id: "p-unique",
      front: "Prefetched New",
      back: "Prefetched Back",
      cefrLevel: null,
      userCardState: userCardState("2026-04-30T00:00:00Z", 0),
      cardgroupId: CG_ID,
    };
    const prefetch = makePrefetchMock([duplicate, freshCard]);

    renderLearnClient([prefetch.mock], initial, {
      skipDefaultPrefetchMocks: true,
    });

    await waitFor(() => {
      expect(prefetch.callCount()).toBe(1);
    });

    await waitFor(() => {
      const latest = capturedCardSnapshots.at(-1);
      expect(latest).toBeDefined();
      expect(latest?.length).toBe(6);
    });

    const mergedCards = capturedCardSnapshots.at(-1);
    if (!mergedCards) throw new Error("capturedCardSnapshots is empty after waitFor");
    const mergedIds = mergedCards.map((c) => c.id);

    expect(mergedIds).toContain("q-1");
    expect(mergedIds).toContain("q-2");
    expect(mergedIds).toContain("q-3");
    expect(mergedIds).toContain("q-4");
    expect(mergedIds).toContain("q-5");
    expect(mergedIds).toContain("p-unique");
    expect(mergedIds.filter((id) => id === "q-3").length).toBe(1);
    expect(mergedIds.filter((id) => id === "p-unique").length).toBe(1);
  });

  it("does not prefetch when queue is above threshold", async () => {
    const initial = makeQueue(PREFETCH_THRESHOLD + 5);
    renderLearnClient([], initial, { skipDefaultPrefetchMocks: true });

    await waitFor(() => {
      expect(screen.getByText("Front 1")).toBeInTheDocument();
    });
  });

  it("does not prefetch when queue is empty", async () => {
    renderLearnClient([], [], { skipDefaultPrefetchMocks: true });

    expect(
      screen.getByRole("heading", { name: "Today's learning is complete" }),
    ).toBeInTheDocument();
  });

  it("warns and re-allows prefetch after a failed attempt", async () => {
    const initial = makeQueue(PREFETCH_THRESHOLD);
    const failingMock = {
      request: {
        query: LearnNextDueCardsDocument,
        variables: { cardgroupId: CG_ID, limit: LEARN_PAGE_LIMIT },
      },
      error: new Error("network failure"),
    };
    const swipe = {
      request: {
        query: HandleSwipeDocument,
        variables: { input: { cardId: "q-1", cardgroupId: CG_ID, rating: 4 } },
      },
      result: {
        data: {
          handleSwipe: { __typename: "HandleSwipeSuccess" as const, counted: true },
        },
      },
    };
    const recovery = makePrefetchMock(makeQueue(1, "r"));

    const consoleWarnSpy = vi.spyOn(console, "warn");

    try {
      const user = userEvent.setup();
      renderLearnClient([failingMock, swipe, recovery.mock], initial, {
        skipDefaultPrefetchMocks: true,
      });

      await waitFor(() => {
        const warnCall = consoleWarnSpy.mock.calls.find(
          (call) => call[0] === "[learn] prefetch failed",
        );
        expect(warnCall).toBeDefined();
      });

      expect(screen.getByText("Front 1")).toBeInTheDocument();

      const warnCall = consoleWarnSpy.mock.calls.find(
        (call) => call[0] === "[learn] prefetch failed",
      );
      expect(warnCall).toBeDefined();
      const payload = warnCall?.[1] as Record<string, unknown>;
      expect(payload).toMatchObject({
        cardgroupId: CG_ID,
        name: expect.any(String),
      });
      expect(payload).not.toHaveProperty("message");

      await user.click(screen.getByRole("button", { name: "Rate as Easy" }));

      await waitFor(() => {
        expect(recovery.callCount()).toBe(1);
      });
    } finally {
      consoleWarnSpy.mockRestore();
    }
  });

  it("does not re-append a still-in-flight swiped card returned by a racing prefetch", async () => {
    // Issue #789: A prefetch can read the swiped card as due before the FSRS write commits.
    const initial = makeQueue(PREFETCH_THRESHOLD + 1);
    const swipedCard = initial[0] as PrefetchCard;
    const freshCard: PrefetchCard = {
      __typename: "Card" as const,
      id: "p-new",
      front: "Prefetched New",
      back: "Prefetched Back",
      cefrLevel: null,
      userCardState: userCardState("2026-04-30T00:00:00Z", 0),
      cardgroupId: CG_ID,
    };
    const prefetch = makePrefetchMock([swipedCard, freshCard]);
    const swipe = {
      request: {
        query: HandleSwipeDocument,
        variables: { input: { cardId: "q-1", cardgroupId: CG_ID, rating: 4 } },
      },
      delay: 80,
      result: {
        data: {
          handleSwipe: { __typename: "HandleSwipeSuccess" as const, counted: true },
        },
      },
    };

    const user = userEvent.setup();
    renderLearnClient([prefetch.mock, swipe], initial, { skipDefaultPrefetchMocks: true });

    await user.click(screen.getByRole("button", { name: "Rate as Easy" }));

    await waitFor(() => {
      expect(prefetch.callCount()).toBe(1);
    });

    await waitFor(() => {
      const latest = capturedCardSnapshots.at(-1);
      expect(latest?.map((c) => c.id)).toContain("p-new");
    });

    const merged = capturedCardSnapshots.at(-1);
    const ids = merged?.map((c) => c.id) ?? [];
    expect(ids).not.toContain("q-1");
  });

  it("does not re-fire prefetch on tail swipes once the due pool is exhausted", async () => {
    // Issue #789: Each tail swipe could otherwise repeat the same empty query.
    const initial = makeQueue(PREFETCH_THRESHOLD);
    const prefetch = makePrefetchMock([]);
    const swipe = {
      request: {
        query: HandleSwipeDocument,
        variables: { input: { cardId: "q-1", cardgroupId: CG_ID, rating: 4 } },
      },
      result: {
        data: {
          handleSwipe: { __typename: "HandleSwipeSuccess" as const, counted: true },
        },
      },
    };

    const user = userEvent.setup();
    renderLearnClient([prefetch.mock, swipe], initial, { skipDefaultPrefetchMocks: true });

    await waitFor(() => {
      expect(prefetch.callCount()).toBe(1);
    });
    // The prefetch continuation must set the exhaustion guard before the swipe.
    await act(async () => {
      await new Promise((resolve) => setTimeout(resolve, 0));
    });

    await user.click(screen.getByRole("button", { name: "Rate as Easy" }));

    await waitFor(() => {
      expect(screen.getByText("Front 2")).toBeInTheDocument();
    });
    await act(async () => {
      await new Promise((resolve) => setTimeout(resolve, 0));
    });

    expect(prefetch.callCount()).toBe(1);
  });

  it("resumes prefetch after a successful swipe clears the exhaustion guard", async () => {
    // Issue #789: A successful swipe can make a card due again.
    const initial = makeQueue(PREFETCH_THRESHOLD);
    const mountPrefetch = makePrefetchMock([]);
    const recoveryCard: PrefetchCard = {
      __typename: "Card" as const,
      id: "r-recovery",
      front: "Recovered Due Card",
      back: "Recovered Back",
      cefrLevel: null,
      userCardState: userCardState("2026-04-30T00:00:00Z", 0),
      cardgroupId: CG_ID,
    };
    const recovery = makePrefetchMock([recoveryCard]);
    const terminator = makePrefetchMock([]);
    const swipe1 = makeSwipeSuccessMock("q-1");
    const swipe2 = makeSwipeSuccessMock("q-2");

    const user = userEvent.setup();
    renderLearnClient(
      [mountPrefetch.mock, recovery.mock, terminator.mock, swipe1.mock, swipe2.mock],
      initial,
      { skipDefaultPrefetchMocks: true },
    );

    await waitFor(() => {
      expect(mountPrefetch.callCount()).toBe(1);
    });
    // The prefetch continuation must set the exhaustion guard before the swipe.
    await act(async () => {
      await new Promise((resolve) => setTimeout(resolve, 0));
    });

    await user.click(screen.getByRole("button", { name: "Rate as Easy" }));
    await waitFor(() => {
      expect(swipe1.wasCalled()).toBe(true);
    });
    // The second swipe could race the first mutation's reset of the exhaustion guard.
    await act(async () => {
      await new Promise((resolve) => setTimeout(resolve, 0));
    });
    await waitFor(() => {
      expect(screen.getByText("Front 2")).toBeInTheDocument();
    });
    expect(recovery.callCount()).toBe(0);

    await user.click(screen.getByRole("button", { name: "Rate as Easy" }));

    await waitFor(() => {
      expect(recovery.callCount()).toBe(1);
    });
    await waitFor(() => {
      const latest = capturedCardSnapshots.at(-1);
      expect(latest?.map((c) => c.id)).toContain("r-recovery");
    });
  });

  it("does not re-append a card whose prefetch snapshot predates its swipe commit", async () => {
    // A stale read can arrive after the swipe settles, so tracking only pending IDs risks a duplicate review.
    // The server excludes cards swiped since StartOfLearnDay (backend/internal/domain/learn_day.go).
    const initial = makeQueue(PREFETCH_THRESHOLD + 1);
    const swipedCard = initial[0] as PrefetchCard;
    const freshCard: PrefetchCard = {
      __typename: "Card" as const,
      id: "p-late",
      front: "Late Prefetched",
      back: "Late Back",
      cefrLevel: null,
      userCardState: userCardState("2026-04-30T00:00:00Z", 0),
      cardgroupId: CG_ID,
    };
    const prefetch = makePrefetchMock([swipedCard, freshCard], { delay: 300 });
    const swipe = makeSwipeSuccessMock("q-1");

    const user = userEvent.setup();
    renderLearnClient([prefetch.mock, swipe.mock], initial, { skipDefaultPrefetchMocks: true });

    await user.click(screen.getByRole("button", { name: "Rate as Easy" }));

    await waitFor(() => {
      expect(swipe.wasCalled()).toBe(true);
    });
    await act(async () => {
      await new Promise((resolve) => setTimeout(resolve, 0));
    });

    await waitFor(
      () => {
        expect(prefetch.callCount()).toBe(1);
      },
      { timeout: 1000 },
    );

    await waitFor(() => {
      const latest = capturedCardSnapshots.at(-1);
      expect(latest?.map((c) => c.id)).toContain("p-late");
    });

    const merged = capturedCardSnapshots.at(-1);
    expect(merged?.map((c) => c.id) ?? []).not.toContain("q-1");
    expect(screen.queryByText("Front 1")).not.toBeInTheDocument();
  });

  it("resets the swiped-session filter when the active cardgroup changes", async () => {
    const OTHER_CG_ID = "cg-2";
    const initial = makeQueue(PREFETCH_THRESHOLD + 1);
    const swipedCard = initial[0] as PrefetchCard;
    const prefetchA = makePrefetchMock([]);
    const prefetchB = makePrefetchMock([{ ...swipedCard, cardgroupId: OTHER_CG_ID }], {
      cardgroupId: OTHER_CG_ID,
    });
    const swipe = makeSwipeSuccessMock("q-1");
    const persistB = {
      request: {
        query: SetLastViewedCardgroupDocument,
        variables: { cardgroupId: OTHER_CG_ID },
      },
      result: {
        data: {
          setLastViewedCardgroup: {
            __typename: "SetLastViewedCardgroupSuccess" as const,
            user: {
              __typename: "User" as const,
              id: "u-default",
              lastViewedCardgroup: { __typename: "Cardgroup" as const, id: OTHER_CG_ID },
            },
          },
        },
      },
    };

    const mocks = [prefetchA.mock, prefetchB.mock, swipe.mock, makeDefaultPersistMock(), persistB];

    const user = userEvent.setup();
    const { rerender } = renderWithIntl(
      <MockedProvider mocks={mocks as never}>
        <LearnClient cardgroupId={CG_ID} initialCards={initial} displayMode="ALWAYS_VISIBLE" />
      </MockedProvider>,
    );

    await user.click(screen.getByRole("button", { name: "Rate as Easy" }));
    await waitFor(() => {
      expect(prefetchA.callCount()).toBe(1);
    });
    // The in-flight guard must clear before the deck switch triggers another prefetch.
    await act(async () => {
      await new Promise((resolve) => setTimeout(resolve, 0));
    });

    rerender(
      <MockedProvider mocks={mocks as never}>
        <LearnClient
          cardgroupId={OTHER_CG_ID}
          initialCards={initial}
          displayMode="ALWAYS_VISIBLE"
        />
      </MockedProvider>,
    );

    await waitFor(() => {
      expect(prefetchB.callCount()).toBe(1);
    });
    await waitFor(() => {
      const latest = capturedCardSnapshots.at(-1);
      expect(latest?.map((c) => c.id)).toContain("q-1");
    });
  });

  it("keeps a swiped id filtered out of a later prefetch within the same learn day", async () => {
    const user = userEvent.setup();
    vi.useFakeTimers({ shouldAdvanceTime: true });
    vi.setSystemTime(new Date("2026-07-20T23:00:00.000Z"));

    const initial = makeQueue(PREFETCH_THRESHOLD + 1);
    const swipedCard = initial[0] as PrefetchCard;
    const makeFresh = (id: string): PrefetchCard => ({
      __typename: "Card" as const,
      id,
      front: `Fresh ${id}`,
      back: `Fresh back ${id}`,
      cefrLevel: null,
      userCardState: userCardState("2026-04-30T00:00:00Z", 0),
      cardgroupId: CG_ID,
    });
    const firstPrefetch = makePrefetchMock([makeFresh("p-1")]);
    const secondPrefetch = makePrefetchMock([swipedCard, makeFresh("p-2")]);

    renderLearnClient(
      [
        firstPrefetch.mock,
        secondPrefetch.mock,
        makeSwipeSuccessMock("q-1").mock,
        makeSwipeSuccessMock("q-2").mock,
      ],
      initial,
      { skipDefaultPrefetchMocks: true },
    );

    await user.click(screen.getByRole("button", { name: "Rate as Easy" }));
    await waitFor(() => {
      expect(firstPrefetch.callCount()).toBe(1);
    });
    await waitFor(() => {
      const latest = capturedCardSnapshots.at(-1);
      expect(latest?.map((c) => c.id)).toContain("p-1");
    });

    await user.click(screen.getByRole("button", { name: "Rate as Easy" }));
    await waitFor(() => {
      expect(secondPrefetch.callCount()).toBe(1);
    });
    await waitFor(() => {
      const latest = capturedCardSnapshots.at(-1);
      expect(latest?.map((c) => c.id)).toContain("p-2");
    });

    const merged = capturedCardSnapshots.at(-1);
    expect(merged?.map((c) => c.id) ?? []).not.toContain("q-1");

    vi.useRealTimers();
  });

  it("clears the swiped-id set and the exhaustion verdict when the learn day rolls over", async () => {
    const user = userEvent.setup();
    vi.useFakeTimers({ shouldAdvanceTime: true });
    vi.setSystemTime(new Date("2026-07-20T23:55:00.000Z"));

    const initial = makeQueue(3);
    const swipedCard = initial[0] as PrefetchCard;
    const mountPrefetch = makePrefetchMock([]);
    const newDayPrefetch = makePrefetchMock([swipedCard], { delay: 300 });
    const terminator = makePrefetchMock([]);
    // An early save would clear the exhaustion guard and mask a missing rollover reset.
    const heldSwipe = { ...makeSwipeSuccessMock("q-1").mock, delay: 250 };
    const rolloverSwipe = makeSwipeSuccessMock("q-2");
    const drainSwipe = makeSwipeSuccessMock("q-3");

    renderLearnClient(
      [
        mountPrefetch.mock,
        newDayPrefetch.mock,
        makePrefetchMock([]).mock,
        terminator.mock,
        heldSwipe,
        rolloverSwipe.mock,
        drainSwipe.mock,
      ],
      initial,
      { skipDefaultPrefetchMocks: true },
    );

    await waitFor(() => {
      expect(mountPrefetch.callCount()).toBe(1);
    });
    await act(async () => {
      await new Promise((resolve) => setTimeout(resolve, 0));
    });

    await user.click(screen.getByRole("button", { name: "Rate as Easy" }));

    vi.setSystemTime(new Date("2026-07-21T00:01:00.000Z"));

    await user.click(screen.getByRole("button", { name: "Rate as Easy" }));

    await user.click(screen.getByRole("button", { name: "Rate as Easy" }));
    expect(screen.getByLabelText("Loading flashcards")).toBeInTheDocument();

    await waitFor(() => {
      expect(newDayPrefetch.callCount()).toBe(1);
    });
    await waitFor(() => {
      const latest = capturedCardSnapshots.at(-1);
      expect(latest?.map((c) => c.id)).toContain("q-1");
    });
    expect(
      screen.queryByRole("heading", { name: "Today's learning is complete" }),
    ).not.toBeInTheDocument();

    // Teardown could race the pending save and prefetch.
    await waitFor(
      () => {
        expect(terminator.callCount()).toBe(1);
      },
      { timeout: 2000 },
    );
    await act(async () => {
      await new Promise((resolve) => setTimeout(resolve, 400));
    });

    vi.useRealTimers();
  });

  it("keeps a card swiped after the rollover filtered out of the prefetch that swipe fires", async () => {
    // Resetting only in the effect would erase the first swipe of the new day and allow a duplicate review.
    const user = userEvent.setup();
    vi.useFakeTimers({ shouldAdvanceTime: true });
    vi.setSystemTime(new Date("2026-07-20T23:59:00.000Z"));

    const initial = makeQueue(PREFETCH_THRESHOLD + 1);
    const swipedCard = initial[0] as PrefetchCard;
    const freshCard: PrefetchCard = {
      __typename: "Card" as const,
      id: "p-new-day",
      front: "New Day Card",
      back: "New Day Back",
      cefrLevel: null,
      userCardState: userCardState("2026-04-30T00:00:00Z", 0),
      cardgroupId: CG_ID,
    };
    const rolloverPrefetch = makePrefetchMock([swipedCard, freshCard]);
    const swipe = makeSwipeSuccessMock("q-1");

    renderLearnClient([rolloverPrefetch.mock, swipe.mock], initial, {
      skipDefaultPrefetchMocks: true,
    });

    vi.setSystemTime(new Date("2026-07-21T00:00:01.000Z"));

    await user.click(screen.getByRole("button", { name: "Rate as Easy" }));

    await waitFor(() => {
      expect(rolloverPrefetch.callCount()).toBe(1);
    });
    await waitFor(() => {
      const latest = capturedCardSnapshots.at(-1);
      expect(latest?.map((c) => c.id)).toContain("p-new-day");
    });
    const merged = capturedCardSnapshots.at(-1);
    expect(merged?.map((c) => c.id) ?? []).not.toContain("q-1");
    expect(screen.queryByText("Front 1")).not.toBeInTheDocument();

    vi.useRealTimers();
  });
});
