import type { RatingTone } from "@/app/learn/[cardgroupId]/_components/types";

// Five leaves room for new cards while keeping repeats within a short session.
const PRACTICE_REQUEUE_OFFSET = 5;

export function advancePracticeQueue<T extends { id: string }>(
  queue: readonly T[],
  cardId: string,
  outcome: RatingTone,
): T[] {
  const idx = queue.findIndex((c) => c.id === cardId);

  if (idx === -1) {
    return [...queue];
  }

  const card = queue[idx];
  if (card === undefined) {
    // This guard satisfies noUncheckedIndexedAccess without an unsafe cast.
    return [...queue];
  }

  const without = [...queue.slice(0, idx), ...queue.slice(idx + 1)];

  if (outcome === "easy") {
    return without;
  }

  const insertAt = Math.min(PRACTICE_REQUEUE_OFFSET, without.length);
  return [...without.slice(0, insertAt), card, ...without.slice(insertAt)];
}

export function refreshPracticeQueue<T extends { id: string }>(
  queue: readonly T[],
  pool: readonly T[],
): T[] {
  const byId = new Map(pool.map((card) => [card.id, card]));
  return queue.map((card) => byId.get(card.id) ?? card);
}
