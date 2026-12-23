export type LearnQueueStatus = "active" | "checking" | "check-failed" | "complete";
export type CompletionCheck = "idle" | "failed" | "confirmed";

export function learnQueueStatus(queueLength: number, check: CompletionCheck): LearnQueueStatus {
  if (queueLength > 0) return "active";
  if (check === "confirmed") return "complete";
  if (check === "failed") return "check-failed";
  return "checking";
}

export type SwipedSession = {
  readonly dayKey: string;
  readonly ids: ReadonlySet<string>;
};

export type PrefetchMerge<T> = {
  readonly queue: T[];
  readonly exhausted: boolean;
};

const NO_SWIPED_IDS: ReadonlySet<string> = new Set<string>();

// A prefetch can beat the FSRS write and return a swiped card, risking a duplicate review.
// Once committed, the swipe creates or updates the FSRS row, excluding the card from both
// new and review windows until the next learning day (00:00 UTC), when it can legitimately be due again.
export function mergePrefetchedCards<T extends { id: string }>(
  current: readonly T[],
  incoming: readonly T[],
  swiped: SwipedSession,
  learnDay: string,
): PrefetchMerge<T> {
  if (incoming.length === 0) {
    return { queue: [...current], exhausted: true };
  }

  const seen = new Set(current.map((card) => card.id));
  const swipedIds = swiped.dayKey === learnDay ? swiped.ids : NO_SWIPED_IDS;
  const additions = incoming.filter((card) => !seen.has(card.id) && !swipedIds.has(card.id));

  if (additions.length === 0) {
    return { queue: [...current], exhausted: true };
  }

  return { queue: [...current, ...additions], exhausted: false };
}
