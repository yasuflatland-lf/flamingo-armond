"use client";

import type { ReactNode } from "react";
import { useCallback, useRef } from "react";
import { LearnActionBar } from "@/app/learn/[cardgroupId]/_components/learn-action-bar";
import type { SwipeCardData } from "@/app/learn/[cardgroupId]/_components/swipe-card";
import type { SwipeCardStackHandle } from "@/app/learn/[cardgroupId]/_components/swipe-card-stack";
import { SwipeCardStack } from "@/app/learn/[cardgroupId]/_components/swipe-card-stack";
import type {
  LearnDisplayMode,
  NonEmptyCards,
  SwipeDirection,
} from "@/app/learn/[cardgroupId]/_components/types";

// Sharing the grid with the skeleton prevents layout shifts when the session loads.
export const SWIPE_SESSION_GRID_CLASS = "grid min-h-0 flex-1 grid-rows-[auto_1fr_auto] gap-3";

type Props<TCard extends SwipeCardData> = {
  cards: NonEmptyCards<TCard>;
  displayMode: LearnDisplayMode;
  onCardSwiped: (card: TCard, direction: SwipeDirection) => void;
  // Without a spacer, grid auto-placement puts the action bar in the card row.
  topSlot?: ReactNode;
};

export function SwipeSession<TCard extends SwipeCardData>({
  cards,
  displayMode,
  onCardSwiped,
  topSlot,
}: Props<TCard>) {
  const swipeStackRef = useRef<SwipeCardStackHandle | null>(null);

  // A stable callback lets LearnActionBar skip re-renders.
  const handleRate = useCallback((direction: SwipeDirection) => {
    swipeStackRef.current?.triggerSwipe(direction);
  }, []);

  return (
    <section className={SWIPE_SESSION_GRID_CLASS}>
      {topSlot ?? <div aria-hidden="true" />}

      <div className="relative flex min-h-0 items-center justify-center overflow-hidden">
        <SwipeCardStack
          ref={swipeStackRef}
          cards={cards}
          displayMode={displayMode}
          onCardSwiped={onCardSwiped}
        />
      </div>
      <LearnActionBar onRate={handleRate} />
    </section>
  );
}
