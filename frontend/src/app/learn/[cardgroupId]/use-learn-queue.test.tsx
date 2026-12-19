// @vitest-environment jsdom
import { act, renderHook } from "@testing-library/react";
import fc from "fast-check";
import { afterEach, expect, it, vi } from "vitest";
import { LEARN_PAGE_LIMIT } from "../queries";
import { type LearnCard, useLearnQueue } from "./use-learn-queue";

const client = vi.hoisted(() => ({ query: vi.fn(), mutate: vi.fn() }));
vi.mock("@apollo/client/react", () => ({
  useApolloClient: () => client,
  useMutation: () => [client.mutate, {}],
}));
vi.mock("next-intl", () => ({ useTranslations: () => (key: string) => key }));

afterEach(() => {
  vi.restoreAllMocks();
  vi.clearAllMocks();
});

function session(count: number) {
  const due = new Map<string, LearnCard>();
  for (let i = 1; i <= count; i++) {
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
  const page = () => [...due.values()].slice(0, LEARN_PAGE_LIMIT);
  const saves: ((fail?: boolean) => void)[] = [];
  const reads: ((fail?: boolean) => void)[] = [];
  client.mutate.mockImplementation(
    ({
      variables: {
        input: { cardId },
      },
    }) =>
      new Promise((resolve, reject) => {
        saves.push((fail) => {
          if (fail) return reject(new Error("save"));
          due.delete(cardId);
          resolve({ data: { handleSwipe: { __typename: "HandleSwipeSuccess" } } });
        });
      }),
  );
  client.query.mockImplementation(() => {
    // Snapshot at dispatch so a delayed prefetch can return already saved cards.
    const learnNextDueCards = page();
    return new Promise((resolve, reject) => {
      reads.push((fail) => {
        if (fail) return reject(new Error("private"));
        resolve({ data: { learnNextDueCards } });
      });
    });
  });
  const initialCards = page();
  const { result, unmount } = renderHook(
    () =>
      useLearnQueue({
        cardgroupId: "group",
        initialCards,
        swipeSaveFailedMessage: "Failed",
      }),
    { reactStrictMode: true },
  );
  function swipe() {
    const card = result.current.queue[0];
    if (!card) throw new Error("No card to swipe");
    act(() => {
      void result.current.onSwipe(card, "right");
    });
  }
  return { result, swipe, due, saves, reads, unmount };
}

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
  expect(result.current.completionCheckError).toBeNull();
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
          // Finish with successful requests so every trace reaches a verdict.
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
