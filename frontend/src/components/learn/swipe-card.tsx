"use client";

import dynamic from "next/dynamic";
import { memo, type RefObject } from "react";
import type { CefrLevel } from "@/generated/graphql";
import type { AnimatedCardHandle } from "./animated-card";
import type { SwipeDirection } from "./types";
import { useFitText } from "./use-fit-text";

// A shared ceiling keeps the headword size stable on reveal. The floor preserves readability.
const FRONT_FIT = { maxPx: 48, minPx: 20 };

// Limit line count to avoid leaving a single word on its own line.
const MIN_WORDS_PER_LINE = 3;

function countWords(text: string): number {
  return text.trim().split(/\s+/).filter(Boolean).length;
}

export type { AnimatedCardHandle } from "./animated-card";

export type SwipeCardData = {
  id: string;
  front: string;
  back: string;
  cefrLevel: CefrLevel | null;
  cardgroupId: string;
};

type Props = {
  card: SwipeCardData;
  isActive: boolean;
  revealed: boolean;
  onReveal: () => void;
  onSwipe: (card: SwipeCardData, direction: SwipeDirection) => void;
  onSwipeProgress?: (direction: SwipeDirection | null, progress: number) => void;
  // A plain prop carries the handle across the next/dynamic boundary.
  handleRef?: RefObject<AnimatedCardHandle | null>;
};

// Load the spring and gesture libraries only on the client to avoid hydration mismatches.
// Chunk failures are rare enough to avoid complicating rendering with a separate error UI.
const AnimatedCard = dynamic(() => import("./animated-card").then((m) => m.AnimatedCard), {
  ssr: false,
});

export function CardContent({ card, revealed }: { card: SwipeCardData; revealed: boolean }) {
  const headwordMaxLines = Math.max(1, Math.ceil(countWords(card.front) / MIN_WORDS_PER_LINE));
  const { ref: frontRef, fontPx } = useFitText<HTMLParagraphElement>(
    card.front,
    FRONT_FIT.maxPx,
    FRONT_FIT.minPx,
    headwordMaxLines,
  );

  return (
    // Reserve the top-right corner for the CEFR badge. FSRS badges (#276, #277) need another corner.
    <div className="relative flex h-full flex-col overflow-hidden rounded-lg border border-border bg-card p-6 shadow-lg">
      {/* Horizontal padding keeps long terms clear of the CEFR badge on narrow screens. */}
      <div className="flex min-h-0 flex-1 flex-col items-center justify-center gap-8 px-10 text-center">
        <p
          ref={frontRef}
          className="max-w-full text-balance break-normal font-semibold leading-tight text-foreground"
          style={{ fontSize: `${fontPx}px` }}
        >
          {card.front}
        </p>
        {revealed ? (
          <p className="max-w-full break-normal text-xl leading-relaxed text-muted-foreground sm:text-2xl">
            {card.back}
          </p>
        ) : (
          <div className="h-16 w-full max-w-full" aria-hidden="true" />
        )}
      </div>
      {!revealed && (
        // The static dot preserves the tap hint for users who prefer reduced motion.
        <span
          data-testid="tap-hint"
          aria-hidden="true"
          className="pointer-events-none absolute right-5 bottom-5 h-10 w-10 rounded-full bg-brand-primary blur-[10px] motion-safe:animate-tap-pulse motion-reduce:opacity-40"
        />
      )}
    </div>
  );
}

// Memoization keeps drag progress updates from re-rendering all three cards.
export const SwipeCard = memo(function SwipeCard(props: Props) {
  return <AnimatedCard {...props} />;
});
