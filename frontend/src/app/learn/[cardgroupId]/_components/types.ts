export type NonEmptyCards<TCard> = readonly [TCard, ...TCard[]];

export function hasCards<TCard>(cards: readonly TCard[]): cards is NonEmptyCards<TCard> {
  return cards.length > 0;
}

// Keep this type in the component layer so UI primitives stay independent of the route client.
export type SwipeDirection = "left" | "right" | "down";

export type RatingTone = "again" | "hard" | "easy";

export const RATING_META: Record<SwipeDirection, { labelKey: RatingTone; tone: RatingTone }> = {
  left: { labelKey: "again", tone: "again" },
  down: { labelKey: "hard", tone: "hard" },
  right: { labelKey: "easy", tone: "easy" },
};

// The three-step UI intentionally skips FSRS grade 3 (Good).
export const SWIPE_RATING: Record<RatingTone, 1 | 2 | 4> = {
  again: 1,
  hard: 2,
  easy: 4,
};

export type { LearnDisplayMode } from "@/generated/graphql";

export type LearnCardPhase = "front_only" | "revealed";
