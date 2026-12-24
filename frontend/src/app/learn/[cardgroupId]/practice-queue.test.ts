import fc from "fast-check";
import { describe, expect, it } from "vitest";
import type { RatingTone } from "@/app/learn/[cardgroupId]/_components/types";
import { advancePracticeQueue, refreshPracticeQueue } from "./practice-queue";

type Card = { id: string; front: string };

function makeCards(count: number): Card[] {
  return Array.from({ length: count }, (_, i) => ({
    id: `card-${i + 1}`,
    front: `Front ${i + 1}`,
  }));
}

const queueWithTarget = fc
  .integer({ min: 1, max: 12 })
  .chain((n) => fc.record({ queue: fc.constant(makeCards(n)), i: fc.integer({ min: 1, max: n }) }))
  .map(({ queue, i }) => ({ queue, cardId: `card-${i}` }));
const ids = (cards: readonly Card[]) => cards.map((c) => c.id);
const others = (cards: readonly Card[], id: string) => ids(cards).filter((x) => x !== id);

describe("advancePracticeQueue laws (property)", () => {
  it("rating the head card step by step keeps every card until it is rated easy (property)", () => {
    const round = fc.record({
      n: fc.integer({ min: 1, max: 12 }),
      ratings: fc.array(fc.constantFrom<RatingTone>("again", "hard", "easy"), { maxLength: 40 }),
    });
    fc.assert(
      fc.property(round, ({ n, ratings }) => {
        let queue = makeCards(n);
        const remaining = new Set(ids(queue));
        for (const rating of ratings) {
          const head = queue[0];
          if (!head) break;
          const before = ids(queue);
          queue = advancePracticeQueue(queue, head.id, rating);
          const after = ids(queue);
          if (rating === "easy") {
            expect(after).toEqual(before.slice(1));
            remaining.delete(head.id);
          } else {
            expect(after).toHaveLength(before.length);
            expect(new Set(after)).toEqual(new Set(before));
            expect(after.indexOf(head.id)).toBe(Math.min(5, before.length - 1));
          }
        }
        expect(new Set(ids(queue))).toEqual(remaining);
      }),
      { examples: [[{ n: 1, ratings: ["again"] }]] },
    );
  });

  it("again/hard moves the card to min(5, length - 1) and keeps the others' order", () => {
    const requeue = fc.constantFrom<RatingTone>("again", "hard");
    fc.assert(
      fc.property(queueWithTarget, requeue, ({ queue, cardId }, outcome) => {
        const result = advancePracticeQueue(queue, cardId, outcome);
        expect(result).toHaveLength(queue.length);
        expect(ids(result).indexOf(cardId)).toBe(Math.min(5, queue.length - 1));
        expect(others(result, cardId)).toEqual(others(queue, cardId));
      }),
    );
  });

  it("easy removes exactly the rated card and keeps the others' order", () => {
    fc.assert(
      fc.property(queueWithTarget, ({ queue, cardId }) => {
        expect(ids(advancePracticeQueue(queue, cardId, "easy"))).toEqual(others(queue, cardId));
      }),
    );
  });

  it("never mutates its input and returns a new array; an absent id yields an equal copy", () => {
    const outcome = fc.constantFrom<RatingTone>("again", "hard", "easy");
    fc.assert(
      fc.property(queueWithTarget, outcome, fc.boolean(), ({ queue, cardId }, o, absent) => {
        const before = ids(queue);
        const result = advancePracticeQueue(queue, absent ? "nonexistent-id" : cardId, o);
        expect(ids(queue)).toEqual(before);
        expect(result).not.toBe(queue);
        if (absent) expect(ids(result)).toEqual(before);
      }),
    );
  });
});

describe("refreshPracticeQueue laws (property)", () => {
  it("preserves queue order and uses matching pool references without mutating either input", () => {
    const card = fc.record({
      id: fc.oneof(fc.string(), fc.integer({ min: 0, max: 5 }).map(String)),
      front: fc.string(),
    });
    const poolCards = fc.uniqueArray(card, { selector: (c) => c.id });
    fc.assert(
      fc.property(fc.array(card), poolCards, (queue, pool) => {
        const before = structuredClone({ queue, pool });
        const result = refreshPracticeQueue(queue, pool);

        expect({ queue, pool }).toEqual(before);
        expect(result).not.toBe(queue);
        expect(result).not.toBe(pool);
        expect(result).toHaveLength(queue.length);
        expect(ids(result)).toEqual(ids(queue));
        queue.forEach((original, index) => {
          expect(result[index]).toBe(pool.find((c) => c.id === original.id) ?? original);
        });
      }),
    );
  });
});
