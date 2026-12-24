// @vitest-environment jsdom
import { CombinedGraphQLErrors } from "@apollo/client/errors";
import { act, renderHook } from "@testing-library/react";
import fc from "fast-check";
import { afterEach, expect, it, vi } from "vitest";
import { dispatchFlamingo, FLAMINGO_EVENT } from "@/lib/events/flamingo-events";
import { IntlWrapper } from "@/test/render-with-intl";
import { LEARN_PAGE_LIMIT } from "../queries";
import { type LearnCard, useLearnQueue } from "./use-learn-queue";

const client = vi.hoisted(() => ({ query: vi.fn(), mutate: vi.fn() }));
vi.mock("@apollo/client/react", () => ({
  useApolloClient: () => client,
  useMutation: () => [client.mutate, {}],
}));

afterEach(() => {
  vi.useRealTimers();
  vi.restoreAllMocks();
  vi.clearAllMocks();
});

function session(count: number) {
  const due = new Map<string, LearnCard>();
  function addCard(i: number) {
    const id = String(i);
    due.set(id, {
      __typename: "Card",
      id,
      front: id,
      back: id,
      cardgroupId: "group",
      cefrLevel: null,
      userCardState: { __typename: "UserCardState", due: "2026-01-01T00:00:00Z", state: 0 },
    });
  }
  for (let i = 1; i <= count; i++) addCard(i);
  const page = () => [...due.values()].slice(0, LEARN_PAGE_LIMIT);
  const saves: ((fail?: boolean, counted?: boolean) => void)[] = [];
  const reads: ((fail?: boolean) => void)[] = [];
  client.mutate.mockImplementation(
    ({
      variables: {
        input: { cardId },
      },
    }) =>
      new Promise((resolve, reject) => {
        saves.push((fail, counted = true) => {
          if (fail) return reject(new Error("save"));
          if (counted) due.delete(cardId);
          resolve({ data: { handleSwipe: { __typename: "HandleSwipeSuccess", counted } } });
        });
      }),
  );
  client.query.mockImplementation(() => {
    // A delayed prefetch can include cards saved after dispatch.
    const learnNextDueCards = page();
    return new Promise((resolve, reject) => {
      reads.push((fail) => {
        if (fail) return reject(new Error("private"));
        resolve({ data: { learnNextDueCards } });
      });
    });
  });
  const initialCards = page();
  const onRatingNotCounted = vi.fn();
  const { result, unmount } = renderHook(
    () =>
      useLearnQueue({
        cardgroupId: "group",
        initialCards,
        onRatingNotCounted,
      }),
    { reactStrictMode: true, wrapper: IntlWrapper },
  );
  function swipe() {
    const card = result.current.queue[0];
    if (!card) throw new Error("No card to swipe");
    act(() => {
      void result.current.onSwipe(card, "right");
    });
  }
  return { result, swipe, addCard, due, saves, reads, unmount, onRatingNotCounted };
}

function announceCard(cardgroupId = "group") {
  act(() => {
    dispatchFlamingo(FLAMINGO_EVENT.cardAdded, { detail: { cardgroupId } });
  });
}

it("calls onRatingNotCounted once when the server did not count the rating", async () => {
  const { swipe, saves, onRatingNotCounted } = session(1);
  swipe();
  await act(async () => saves.pop()?.(false, false));
  expect(onRatingNotCounted).toHaveBeenCalledTimes(1);
});

it("does not call onRatingNotCounted for a counted rating", async () => {
  const { swipe, saves, onRatingNotCounted } = session(1);
  swipe();
  await act(async () => saves.pop()?.());
  expect(onRatingNotCounted).not.toHaveBeenCalled();
});

it("serves a card again when its rating was not counted and the server still returns it", async () => {
  const { result, swipe, saves, reads } = session(1);
  const card = result.current.queue[0];
  swipe();
  await act(async () => saves.pop()?.(false, false));
  expect(reads).toHaveLength(2);
  await act(async () => reads.pop()?.());
  expect(result.current.status).toBe("active");
  expect(result.current.queue).toEqual([card]);
});

it("drops a prefetch sent before the learning day changed", async () => {
  vi.useFakeTimers({ toFake: ["Date"] });
  vi.setSystemTime(new Date("2026-07-20T23:59:00Z"));
  const { result, swipe, saves, reads } = session(3);
  swipe();
  await act(async () => saves.shift()?.());
  expect(reads).toHaveLength(1);

  vi.setSystemTime(new Date("2026-07-21T00:00:01Z"));
  swipe();
  await act(async () => reads.shift()?.());
  expect(result.current.queue.map((card) => card.id)).toEqual(["3"]);
});

it("re-checks and serves a card added while the queue is complete", async () => {
  const { result, addCard, reads } = session(0);
  expect(result.current.status).toBe("complete");
  addCard(1);
  announceCard();
  expect(result.current.status).toBe("checking");
  expect(reads).toHaveLength(1);
  await act(async () => reads.shift()?.());
  expect(result.current.status).toBe("active");
  expect(result.current.queue.map((card) => card.id)).toEqual(["1"]);
});

it("ignores a card-added event for another cardgroup", () => {
  const { result } = session(0);
  announceCard("other");
  expect(result.current.status).toBe("complete");
  expect(client.query).not.toHaveBeenCalled();
});

it.each([false, true])(
  "supersedes an in-flight completion check when a card is added (rejected: %s)",
  async (reject) => {
    const { result, swipe, saves, reads, addCard } = session(1);
    swipe();
    await act(async () => reads.shift()?.());
    await act(async () => saves.pop()?.());
    expect(reads).toHaveLength(1);
    addCard(2);
    announceCard();
    expect(reads).toHaveLength(2);
    await act(async () => reads.shift()?.(reject));
    expect(result.current.status).toBe("checking");
    expect(result.current.completionCheckFailure).toBeNull();
    await act(async () => reads.shift()?.());
    expect(result.current.status).toBe("active");
    expect(result.current.queue.map((card) => card.id)).toEqual(["2"]);
  },
);

const unauthenticated = new CombinedGraphQLErrors({
  errors: [{ message: "expired", extensions: { code: "UNAUTHENTICATED" } }],
});

it("reports session-expired without a retry when the swipe is rejected as UNAUTHENTICATED", async () => {
  vi.spyOn(console, "error").mockImplementation(() => {});
  const { result } = session(1);
  const card = result.current.queue[0];
  if (!card) throw new Error("No card to swipe");
  client.mutate.mockRejectedValueOnce(unauthenticated);
  await act(async () => result.current.onSwipe(card, "right"));
  expect(result.current.swipeFailure).toStrictEqual({ kind: "session-expired" });
  expect(result.current.queue[0]).toEqual(card);
});

it("reports session-expired when the completion check is rejected as UNAUTHENTICATED", async () => {
  vi.spyOn(console, "warn").mockImplementation(() => {});
  const { result, swipe, saves } = session(1);
  client.query.mockRejectedValueOnce(unauthenticated);
  swipe();
  await act(async () => saves.pop()?.());
  expect(result.current.status).toBe("check-failed");
  expect(result.current.completionCheckFailure).toEqual({ kind: "session-expired" });
});

it("serves the 21st due card when every prefetch raced the first 20 swipes", async () => {
  const { result, swipe, saves, reads } = session(21);
  for (let i = 0; i < 20; i++) swipe();
  expect(saves).toHaveLength(20);
  expect(reads).toHaveLength(1);
  await act(async () => reads.shift()?.());
  await act(async () => {
    for (const save of saves.splice(0)) save();
  });
  await act(async () => reads.shift()?.());
  expect(result.current.queue.map((card) => card.id)).toEqual(["21"]);
});

it("does not report complete while a swipe mutation is pending", async () => {
  const { result, swipe, saves, reads } = session(2);
  swipe();
  swipe();
  await act(async () => reads.shift()?.());
  await act(async () => saves.pop()?.());
  expect(result.current.status).toBe("checking");
  expect(reads).toHaveLength(0);
  await act(async () => saves.pop()?.());
  expect(reads).toHaveLength(1);
  await act(async () => reads.shift()?.());
  expect(result.current.status).toBe("complete");
});

it("issues the check even when a prefetch never resolves", async () => {
  const { result, swipe, saves, reads } = session(1);
  swipe();
  await act(async () => saves.pop()?.());
  expect(reads).toHaveLength(2);
  expect(client.query).toHaveBeenLastCalledWith(
    expect.objectContaining({
      fetchPolicy: "network-only",
      context: { queryDeduplication: false },
    }),
  );
  await act(async () => reads.pop()?.());
  expect(result.current.status).toBe("complete");
});

it("a failed check reports check-failed and retry recovers", async () => {
  const warn = vi.spyOn(console, "warn").mockImplementation(() => {});
  const { result, swipe, saves, reads } = session(1);
  swipe();
  await act(async () => saves.pop()?.());
  await act(async () => reads.pop()?.(true));
  expect(result.current.status).toBe("check-failed");
  expect(warn).toHaveBeenCalledWith("[learn] completion check failed", {
    cardgroupId: "group",
    name: "Error",
  });
  expect(reads).toHaveLength(1);
  act(() => result.current.retryCompletionCheck());
  expect(result.current.status).toBe("checking");
  expect(result.current.completionCheckFailure).toBeNull();
  await act(async () => reads.pop()?.());
  expect(result.current.status).toBe("complete");
  act(() => result.current.retryCompletionCheck());
  expect(reads).toHaveLength(1);
});

it("ignores a completion verdict that predates a newer swipe", async () => {
  const { result, swipe, saves, reads } = session(21);
  for (let i = 0; i < 14; i++) swipe();
  await act(async () => {
    for (const save of saves.splice(0)) save();
  });
  for (let i = 0; i < 6; i++) swipe();
  await act(async () => {
    for (const save of saves.splice(0)) save();
  });
  const oldCheck = reads.pop();
  await act(async () => reads.shift()?.());
  swipe();
  await act(async () => oldCheck?.());
  expect(result.current.status).toBe("checking");
  await act(async () => saves.pop()?.());
  await act(async () => reads.pop()?.());
  expect(result.current.status).toBe("complete");
});

it("status is complete only when the server holds no unswiped due card", async () => {
  vi.spyOn(console, "error").mockImplementation(() => {});
  vi.spyOn(console, "warn").mockImplementation(() => {});
  const event = fc.record({
    action: fc.constantFrom("swipe", "save", "read"),
    index: fc.nat(),
    fail: fc.boolean(),
  });
  await fc.assert(
    fc.asyncProperty(
      fc.integer({ min: 1, max: 45 }),
      fc.array(event, { minLength: 10, maxLength: 100 }),
      async (count, events) => {
        const { result, swipe, saves, reads, due, unmount } = session(count);
        function invariant() {
          if (result.current.status === "complete") expect(due.size).toBe(0);
        }
        try {
          for (const { action, index, fail } of events) {
            if (action === "swipe" && result.current.queue.length) swipe();
            else {
              const pending = action === "read" ? reads : saves;
              if (pending.length)
                await act(async () => pending.splice(index % pending.length, 1)[0]?.(fail));
            }
            invariant();
          }
          // Every trace needs to reach a verdict.
          for (let i = 0; i < 4 * count + 10 && result.current.status !== "complete"; i++) {
            if (result.current.queue.length) swipe();
            else if (saves.length) await act(async () => saves.pop()?.());
            else if (result.current.status === "check-failed")
              act(() => result.current.retryCompletionCheck());
            else await act(async () => reads.pop()?.());
            invariant();
          }
          expect(result.current.status).toBe("complete");
        } finally {
          unmount();
        }
      },
    ),
    { numRuns: 30 },
  );
});
