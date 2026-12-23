// @vitest-environment happy-dom
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { InMemoryCache } from "@apollo/client";
import { MockedProvider } from "@apollo/client/testing/react";
import { act, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { GraphQLError } from "graphql";
import { type RefObject, useImperativeHandle, useRef } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { CardContent, type SwipeCardData } from "@/components/learn/swipe-card";
import type { SwipeCardStackHandle } from "@/components/learn/swipe-card-stack";
import type { NonEmptyCards } from "@/components/learn/types";
import { PracticeTodaysCardsDocument } from "@/generated/graphql";
import { renderWithIntl } from "@/test/render-with-intl";
import {
  type ApolloMockLeakSpyResult,
  installApolloMockLeakSpy,
} from "../../../../__tests__/utils/mock-apollo-paginated";
import jaMessages from "../../../../messages/ja.json";
import { PracticeClient } from "./practice-client";

// Rendering CardContent directly makes the front text queryable without loading AnimatedCard.
type SwipeCardStackOnCardSwiped = Parameters<
  typeof import("@/components/learn/swipe-card-stack")["SwipeCardStack"]
>[0]["onCardSwiped"];

vi.mock("@/components/learn/swipe-card-stack", () => ({
  SwipeCardStack: (props: {
    cards: NonEmptyCards<SwipeCardData>;
    onCardSwiped: SwipeCardStackOnCardSwiped;
    ref?: RefObject<SwipeCardStackHandle | null>;
  }) => {
    const activeCardRef = useRef(props.cards[0]);
    activeCardRef.current = props.cards[0];

    useImperativeHandle(props.ref, () => ({
      triggerSwipe: (direction: "left" | "right" | "down") => {
        props.onCardSwiped(activeCardRef.current, direction);
      },
    }));

    const activeCard = props.cards[0];
    return <CardContent card={activeCard} revealed={true} />;
  },
}));

vi.mock("@/components/learn/learn-action-bar", () => ({
  LearnActionBar: (props: { onRate: (d: "left" | "down" | "right") => void }) => (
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
  ),
}));

// Leave mutations unmocked so the leak spy catches any write during practice.
let leakSpy: ApolloMockLeakSpyResult;

beforeEach(() => {
  vi.useRealTimers();
  leakSpy = installApolloMockLeakSpy({
    operationNames: ["PracticeTodaysCards", "HandleSwipe", "SetLastViewedCardgroup"],
  });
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

function makeCard(id: string, front: string, back: string): SwipeCardData & { __typename: "Card" } {
  return {
    __typename: "Card" as const,
    id,
    front,
    back,
    cefrLevel: null,
    userCardState: userCardState("2026-04-30T00:00:00Z", 0),
    cardgroupId: CG_ID,
  };
}

function makePracticeMock(cards: ReturnType<typeof makeCard>[], opts?: { delay?: number }) {
  let calls = 0;
  const mock = {
    request: {
      query: PracticeTodaysCardsDocument,
      variables: { cardgroupId: CG_ID },
    },
    ...(opts?.delay !== undefined ? { delay: opts.delay } : {}),
    result: () => {
      calls += 1;
      return { data: { practiceTodaysCards: cards } };
    },
  };
  return { mock, callCount: () => calls };
}

function makePracticeErrorMock() {
  return {
    request: {
      query: PracticeTodaysCardsDocument,
      variables: { cardgroupId: CG_ID },
    },
    error: new Error("network down"),
  };
}

function makePracticeFieldErrorMock() {
  return {
    request: {
      query: PracticeTodaysCardsDocument,
      variables: { cardgroupId: CG_ID },
    },
    result: {
      errors: [
        new GraphQLError("cardgroup not found", {
          extensions: { code: "BAD_USER_INPUT", field: "cardgroupId" },
        }),
      ],
    },
  };
}

function renderPractice(mocks: unknown[], locale: "en" | "ja" = "en") {
  const cache = new InMemoryCache();
  renderWithIntl(
    <MockedProvider cache={cache} mocks={mocks as never}>
      <PracticeClient cardgroupId={CG_ID} />
    </MockedProvider>,
    locale === "ja" ? { locale, messages: jaMessages } : {},
  );
  return cache;
}

async function updateBack(cache: InMemoryCache, id: string, back: string) {
  await act(async () => {
    expect(
      cache.modify({
        id: cache.identify({ __typename: "Card", id }),
        fields: { back: () => back },
      }),
    ).toBe(true);
    // Apollo schedules cache notifications asynchronously.
    await new Promise((resolve) => setTimeout(resolve, 0));
  });
}

// Backend messages may echo user-authored card content.
function expectMessageFreeFailureLog(
  consoleErrorSpy: ReturnType<typeof vi.spyOn>,
): Record<string, unknown> {
  const logCall = consoleErrorSpy.mock.calls.find(
    (call: unknown[]) => call[0] === "[PracticeClient] query failed",
  );
  expect(logCall).toBeDefined();
  const payload = logCall?.[1] as Record<string, unknown>;
  expect(payload).not.toHaveProperty("message");
  return payload;
}

describe("<PracticeClient>", () => {
  it("renders the card stack and the persistent practice banner for a non-empty pool", async () => {
    const { mock } = makePracticeMock([
      makeCard("c-1", "Hello", "Hola"),
      makeCard("c-2", "Bye", "Adios"),
      makeCard("c-3", "Yes", "Si"),
    ]);
    renderPractice([mock]);

    await waitFor(() => {
      expect(screen.getByText("Hello")).toBeInTheDocument();
    });
    expect(screen.getByText("Practice — swipes aren't recorded")).toBeInTheDocument();
  });

  it("shows the empty terminal state with no Study again button when the pool is empty", async () => {
    const { mock } = makePracticeMock([]);
    renderPractice([mock]);

    await waitFor(() => {
      expect(
        screen.getByRole("heading", { name: "No cards practiced today yet" }),
      ).toBeInTheDocument();
    });
    expect(screen.queryByRole("button", { name: "Study again" })).not.toBeInTheDocument();
    leakSpy.assertNoLeaks();
  });

  it("advances the round locally without firing any mutation; retiring all cards completes the round", async () => {
    const user = userEvent.setup();
    const { mock } = makePracticeMock([
      makeCard("c-1", "Hello", "Hola"),
      makeCard("c-2", "Bye", "Adios"),
    ]);
    renderPractice([mock]);

    await waitFor(() => {
      expect(screen.getByText("Hello")).toBeInTheDocument();
    });

    await user.click(screen.getByRole("button", { name: "Rate as Easy" }));
    await waitFor(() => {
      expect(screen.getByText("Bye")).toBeInTheDocument();
    });
    await user.click(screen.getByRole("button", { name: "Rate as Easy" }));

    await waitFor(() => {
      expect(screen.getByRole("heading", { name: "Practice complete" })).toBeInTheDocument();
    });
    expect(screen.getByRole("button", { name: "Study again" })).toBeInTheDocument();

    leakSpy.assertNoLeaks();
  });

  it("keeps finished cards finished when a card still in the queue changes in the cache", async () => {
    const user = userEvent.setup();
    const { mock } = makePracticeMock([
      makeCard("c-1", "Hello", "Hola"),
      makeCard("c-2", "Bye", "Adios"),
      makeCard("c-3", "Yes", "Si"),
    ]);
    const cache = renderPractice([mock]);
    await user.click(await screen.findByRole("button", { name: "Rate as Easy" }));
    await user.click(screen.getByRole("button", { name: "Rate as Easy" }));
    expect(screen.getByText("Yes")).toBeInTheDocument();

    await updateBack(cache, "c-3", "Updated");
    expect(screen.queryByText("Hello")).not.toBeInTheDocument();
    expect(await screen.findByText("Updated")).toBeInTheDocument();
    expect(screen.getByText("Yes")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Rate as Easy" }));
    expect(await screen.findByRole("heading", { name: "Practice complete" })).toBeInTheDocument();
  });

  it("does not bring back a finished card when that card changes in the cache", async () => {
    const user = userEvent.setup();
    const { mock } = makePracticeMock([
      makeCard("c-1", "Hello", "Hola"),
      makeCard("c-2", "Bye", "Adios"),
    ]);
    const cache = renderPractice([mock]);
    await user.click(await screen.findByRole("button", { name: "Rate as Easy" }));

    await updateBack(cache, "c-1", "Updated");
    expect(screen.queryByText("Hello")).not.toBeInTheDocument();
    expect(screen.getByText("Bye")).toBeInTheDocument();
  });

  it.each(["en", "ja"] as const)(
    "shows a sign-in link instead of Retry when the query fails as UNAUTHENTICATED (%s)",
    async (locale) => {
      const spy = vi.spyOn(console, "error").mockImplementation(() => {});
      try {
        const error = new GraphQLError("Expired", { extensions: { code: "UNAUTHENTICATED" } });
        renderPractice(
          [
            {
              request: { query: PracticeTodaysCardsDocument, variables: { cardgroupId: CG_ID } },
              result: { errors: [error] },
            },
          ],
          locale,
        );

        const banner = await screen.findByTestId("practice-auth-error");
        expect(banner).toHaveTextContent(
          locale === "ja" ? jaMessages.Learn.sessionExpired : "Your session has expired.",
        );
        const name = locale === "ja" ? jaMessages.Learn.signInAgain : "Sign in again";
        expect(screen.getByRole("link", { name })).toHaveAttribute("href", "/login");
        expect(
          screen.queryByRole("button", {
            name: locale === "ja" ? jaMessages.Common.retry : "Retry",
          }),
        ).not.toBeInTheDocument();
      } finally {
        spy.mockRestore();
      }
    },
  );

  it.each(["Again", "Hard"])(
    "re-queues the card on %s so the round does not complete",
    async (rating) => {
      const user = userEvent.setup();
      const { mock } = makePracticeMock([
        makeCard("c-1", "Hello", "Hola"),
        makeCard("c-2", "Bye", "Adios"),
      ]);
      renderPractice([mock]);

      await waitFor(() => {
        expect(screen.getByText("Hello")).toBeInTheDocument();
      });

      await user.click(screen.getByRole("button", { name: `Rate as ${rating}` }));

      await waitFor(() => {
        expect(screen.getByText("Bye")).toBeInTheDocument();
      });

      await user.click(screen.getByRole("button", { name: "Rate as Easy" }));
      await waitFor(() => {
        expect(screen.getByText("Hello")).toBeInTheDocument();
      });
      expect(screen.queryByRole("heading", { name: "Practice complete" })).not.toBeInTheDocument();
      expect(screen.getByText("Practice — swipes aren't recorded")).toBeInTheDocument();
      leakSpy.assertNoLeaks();
    },
  );

  it("restarts the round and re-fetches a fresh pool when Study again is clicked", async () => {
    const user = userEvent.setup();
    const first = makePracticeMock([makeCard("c-1", "Hello", "Hola")]);
    const second = makePracticeMock([makeCard("c-9", "Restart", "Reinicio")]);
    renderPractice([first.mock, second.mock]);

    await waitFor(() => {
      expect(screen.getByText("Hello")).toBeInTheDocument();
    });

    await user.click(screen.getByRole("button", { name: "Rate as Easy" }));
    await waitFor(() => {
      expect(screen.getByRole("heading", { name: "Practice complete" })).toBeInTheDocument();
    });

    await user.click(screen.getByRole("button", { name: "Study again" }));

    await waitFor(() => {
      expect(second.callCount()).toBe(1);
    });
    await waitFor(() => {
      expect(screen.getByText("Restart")).toBeInTheDocument();
    });
    leakSpy.assertNoLeaks();
  });

  it("renders the skeleton while the initial fetch is in flight, before data resolves", async () => {
    const { mock } = makePracticeMock([makeCard("c-1", "Hello", "Hola")], { delay: 30 });
    renderPractice([mock]);

    expect(screen.getByLabelText("Loading flashcards")).toBeInTheDocument();
    expect(screen.queryByText("Hello")).not.toBeInTheDocument();

    await waitFor(() => {
      expect(screen.getByText("Hello")).toBeInTheDocument();
    });
    expect(screen.queryByLabelText("Loading flashcards")).not.toBeInTheDocument();
    leakSpy.assertNoLeaks();
  });

  it("shows an error banner with a Retry button on initial-load failure, and Retry recovers", async () => {
    const consoleErrorSpy = vi.spyOn(console, "error").mockImplementation(() => {});
    const success = makePracticeMock([makeCard("c-1", "Hello", "Hola")]);
    renderPractice([makePracticeErrorMock(), success.mock]);

    await waitFor(() => {
      expect(screen.getByRole("alert")).toBeInTheDocument();
    });
    const retry = screen.getByRole("button", { name: "Retry" });
    expect(retry).toBeInTheDocument();

    expect(expectMessageFreeFailureLog(consoleErrorSpy)).toMatchObject({ cardgroupId: CG_ID });

    const user = userEvent.setup();
    await user.click(retry);

    await waitFor(() => {
      expect(screen.getByText("Hello")).toBeInTheDocument();
    });
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
    leakSpy.assertNoLeaks();
    consoleErrorSpy.mockRestore();
  });

  it("shows an error banner with Retry (not a silent completion screen) when Study-again refetch fails", async () => {
    const consoleErrorSpy = vi.spyOn(console, "error").mockImplementation(() => {});
    const user = userEvent.setup();
    const first = makePracticeMock([makeCard("c-1", "Hello", "Hola")]);
    renderPractice([first.mock, makePracticeErrorMock()]);

    await waitFor(() => {
      expect(screen.getByText("Hello")).toBeInTheDocument();
    });

    await user.click(screen.getByRole("button", { name: "Rate as Easy" }));
    await waitFor(() => {
      expect(screen.getByRole("heading", { name: "Practice complete" })).toBeInTheDocument();
    });

    await user.click(screen.getByRole("button", { name: "Study again" }));

    await waitFor(() => {
      expect(screen.getByRole("alert")).toBeInTheDocument();
    });
    expect(screen.getByRole("button", { name: "Retry" })).toBeInTheDocument();
    expect(screen.queryByRole("heading", { name: "Practice complete" })).not.toBeInTheDocument();

    expectMessageFreeFailureLog(consoleErrorSpy);

    leakSpy.assertNoLeaks();
    consoleErrorSpy.mockRestore();
  });

  it("renders fallback banner copy (not an empty box) on a field-level BAD_USER_INPUT error", async () => {
    const consoleErrorSpy = vi.spyOn(console, "error").mockImplementation(() => {});
    renderPractice([makePracticeFieldErrorMock()]);

    await waitFor(() => {
      expect(screen.getByRole("alert")).toBeInTheDocument();
    });

    const alert = screen.getByRole("alert");
    expect(alert).toHaveTextContent("Could not load today's practice cards. Please try again.");
    expect(alert.textContent?.trim().length ?? 0).toBeGreaterThan(0);
    expect(screen.getByRole("button", { name: "Retry" })).toBeInTheDocument();

    expectMessageFreeFailureLog(consoleErrorSpy);

    leakSpy.assertNoLeaks();
    consoleErrorSpy.mockRestore();
  });

  it("shows the skeleton (not the completion screen) while a Study-again restart is in flight", async () => {
    const user = userEvent.setup();
    const first = makePracticeMock([makeCard("c-1", "Hello", "Hola")]);
    const second = makePracticeMock([makeCard("c-9", "Restart", "Reinicio")], { delay: 40 });
    renderPractice([first.mock, second.mock]);

    await waitFor(() => {
      expect(screen.getByText("Hello")).toBeInTheDocument();
    });

    await user.click(screen.getByRole("button", { name: "Rate as Easy" }));
    await waitFor(() => {
      expect(screen.getByRole("heading", { name: "Practice complete" })).toBeInTheDocument();
    });

    // A stale completion screen makes Study again look unresponsive and invites a double-click.
    await user.click(screen.getByRole("button", { name: "Study again" }));

    await waitFor(() => {
      expect(screen.getByLabelText("Loading flashcards")).toBeInTheDocument();
    });
    expect(screen.queryByRole("heading", { name: "Practice complete" })).not.toBeInTheDocument();

    await waitFor(() => {
      expect(screen.getByText("Restart")).toBeInTheDocument();
    });
    leakSpy.assertNoLeaks();
  });
});

// Function.toString() cannot expose module-level imports.
describe("PracticeClient FSRS-safe source guards", () => {
  const source = readFileSync(
    join(process.cwd(), "src/app/learn/[cardgroupId]/practice-client.tsx"),
    "utf8",
  );

  it("never references the HandleSwipe mutation", () => {
    expect(source).not.toContain("HandleSwipeMutation");
  });

  it("never imports or calls useMutation", () => {
    expect(source).not.toContain("useMutation");
  });

  it("never declares an optimisticResponse", () => {
    expect(source).not.toContain("optimisticResponse");
  });
});
