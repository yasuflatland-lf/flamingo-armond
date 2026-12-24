import fc from "fast-check";
import { describe, expect, it } from "vitest";
import { learnQueueStatus, mergePrefetchedCards, type SwipedSession } from "./learn-queue";

type Card = { id: string; front: string };

const TODAY = "2026-07-20";
const YESTERDAY = "2026-07-19";

function makeCards(ids: readonly string[]): Card[] {
  return ids.map((id) => ({ id, front: `Front ${id}` }));
}

function swipes(dayKey: string, ids: readonly string[]): SwipedSession {
  return { dayKey, ids: new Set(ids) };
}

const ID_POOL = ["a", "b", "c", "d", "e", "f", "g"];
// The server never repeats a card ID within a batch.
const cardsArb = fc.uniqueArray(fc.constantFrom(...ID_POOL), { maxLength: 5 }).map(makeCards);
const mergeInput = fc.record({
  current: cardsArb,
  incoming: cardsArb,
  swipedIds: fc.uniqueArray(fc.constantFrom(...ID_POOL), { maxLength: 4 }),
  sameDay: fc.boolean(),
});

describe("mergePrefetchedCards laws (property)", () => {
  it("keeps the queue as a prefix and appends only unseen incoming cards, in server order (property)", () => {
    fc.assert(
      fc.property(mergeInput, ({ current, incoming, swipedIds, sameDay }) => {
        const swiped = swipes(sameDay ? TODAY : YESTERDAY, swipedIds);
        const result = mergePrefetchedCards(current, incoming, swiped, TODAY);
        const tail = result.queue.slice(current.length);

        for (const [i, card] of current.entries()) expect(result.queue[i]).toBe(card);

        let previous = -1;
        for (const card of tail) {
          const index = incoming.indexOf(card, previous + 1);
          expect(index).toBeGreaterThan(previous);
          previous = index;
        }

        const queued = new Set(current.map((card) => card.id));
        for (const { id } of tail) {
          expect(queued.has(id)).toBe(false);
          if (sameDay) expect(swipedIds).not.toContain(id);
        }
        for (const card of incoming) {
          if (tail.includes(card)) continue;
          expect(queued.has(card.id) || (sameDay && swipedIds.includes(card.id))).toBe(true);
        }

        expect(result.exhausted).toBe(tail.length === 0);
        const again = mergePrefetchedCards(result.queue, incoming, swiped, TODAY);
        expect(again.queue.map((card) => card.id)).toEqual(result.queue.map((card) => card.id));
        expect(again.exhausted).toBe(true);
      }),
      {
        examples: [
          [
            {
              current: makeCards(["a"]),
              incoming: makeCards(["x", "y"]),
              swipedIds: ["x", "y"],
              sameDay: false,
            },
          ],
          [
            {
              current: makeCards(["x"]),
              incoming: makeCards(["x", "y"]),
              swipedIds: ["x", "y"],
              sameDay: false,
            },
          ],
          [
            {
              current: makeCards(["a"]),
              incoming: makeCards(["x", "y"]),
              swipedIds: ["x", "y"],
              sameDay: true,
            },
          ],
        ],
      },
    );
  });

  it("never mutates its inputs and always returns a new queue array", () => {
    fc.assert(
      fc.property(mergeInput, ({ current, incoming, swipedIds, sameDay }) => {
        const swiped = swipes(sameDay ? TODAY : YESTERDAY, swipedIds);
        const snapshot = JSON.stringify([current, incoming, [...swiped.ids]]);
        const result = mergePrefetchedCards(current, incoming, swiped, TODAY);
        expect(JSON.stringify([current, incoming, [...swiped.ids]])).toBe(snapshot);
        expect(result.queue).not.toBe(current);
      }),
    );
  });
});

describe("learnQueueStatus", () => {
  it.each([
    [1, "idle", "active"],
    [1, "confirmed", "active"],
    [1, "failed", "active"],
    [0, "confirmed", "complete"],
    [0, "failed", "check-failed"],
    [0, "idle", "checking"],
  ] as const)("maps length %i and %s to %s", (length, check, expected) => {
    expect(learnQueueStatus(length, check)).toBe(expected);
  });
});
