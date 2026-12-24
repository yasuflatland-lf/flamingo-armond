"use client";

import { useTranslations } from "next-intl";
import type { RefObject } from "react";
import {
  useCallback,
  useEffect,
  useImperativeHandle,
  useLayoutEffect,
  useRef,
  useState,
} from "react";
import { useReducedMotion } from "@/lib/use-reduced-motion";
import { type AnimatedCardHandle, SwipeCard, type SwipeCardData } from "./swipe-card";
import { SwipeDirectionOverlay } from "./swipe-direction-overlay";
import type { LearnCardPhase, LearnDisplayMode, NonEmptyCards, SwipeDirection } from "./types";

export type SwipeCardStackHandle = {
  triggerSwipe: (direction: SwipeDirection) => void;
};

type Props<TCard extends SwipeCardData> = {
  cards: NonEmptyCards<TCard>;
  displayMode: LearnDisplayMode;
  onCardSwiped: (card: TCard, direction: SwipeDirection) => void;
  // forwardRef would erase TCard and break inference at call sites.
  ref?: RefObject<SwipeCardStackHandle | null>;
};

function cardInstanceKey(cardId: string, commits: number): string {
  return `${cardId}:${commits}`;
}

function initialPhaseForDisplayMode(displayMode: LearnDisplayMode): LearnCardPhase {
  return displayMode === "ALWAYS_VISIBLE" ? "revealed" : "front_only";
}

// A 0.04 progress step saves renders while changing opacity by an imperceptible 0.03.
const SWIPE_PROGRESS_EPSILON = 0.04;

export function SwipeCardStack<TCard extends SwipeCardData>({
  cards,
  displayMode,
  onCardSwiped,
  ref,
}: Props<TCard>) {
  const t = useTranslations("Learn");
  const activeCard = cards[0];
  const [commitCounts, setCommitCounts] = useState<ReadonlyMap<string, number>>(() => new Map());
  const activeKey = cardInstanceKey(activeCard.id, commitCounts.get(activeCard.id) ?? 0);
  const [activeCardPhase, setActiveCardPhase] = useState<{
    cardKey: string;
    phase: LearnCardPhase;
  }>(() => ({
    cardKey: activeKey,
    phase: initialPhaseForDisplayMode(displayMode),
  }));
  const phase =
    activeCardPhase.cardKey === activeKey
      ? activeCardPhase.phase
      : initialPhaseForDisplayMode(displayMode);
  const activeCardRevealed = phase === "revealed";

  // Local state keeps pointer moves from re-rendering the entire parent subtree.
  const [swipeDirection, setSwipeDirection] = useState<SwipeDirection | null>(null);
  const [swipeProgress, setSwipeProgress] = useState(0);
  // Resets outside the progress handler must also update the comparison baseline.
  const swipeStateRef = useRef({ direction: swipeDirection, progress: swipeProgress });
  swipeStateRef.current = { direction: swipeDirection, progress: swipeProgress };
  const reducedMotion = useReducedMotion();
  const reducedMotionRef = useRef(reducedMotion);
  useEffect(() => {
    reducedMotionRef.current = reducedMotion;
  }, [reducedMotion]);

  // The ref avoids re-registering the keydown listener on every card change.
  const activeCardRef = useRef(activeCard);
  const activeKeyRef = useRef(activeKey);
  useLayoutEffect(() => {
    activeCardRef.current = activeCard;
    activeKeyRef.current = activeKey;
  }, [activeCard, activeKey]);

  const activeCardHandleRef = useRef<AnimatedCardHandle | null>(null);

  // A gesture and a rating button can race to commit the same card.
  const exitingCardIdRef = useRef<string | null>(null);

  // Keep the imperative handle stable even when the parent recreates onCardSwiped.
  const onCardSwipedRef = useRef(onCardSwiped);
  useLayoutEffect(() => {
    onCardSwipedRef.current = onCardSwiped;
  }, [onCardSwiped]);

  const handleReveal = useCallback(() => {
    setActiveCardPhase({ cardKey: activeKeyRef.current, phase: "revealed" });
  }, []);

  const handleSwipeProgress = useCallback((direction: SwipeDirection | null, progress: number) => {
    const prev = swipeStateRef.current;
    if (
      direction !== null &&
      direction === prev.direction &&
      Math.abs(progress - prev.progress) < SWIPE_PROGRESS_EPSILON
    ) {
      return;
    }
    setSwipeDirection(direction);
    setSwipeProgress(progress);
  }, []);

  const commitCard = useCallback((card: SwipeCardData, direction: SwipeDirection) => {
    if (exitingCardIdRef.current === card.id) return;
    exitingCardIdRef.current = card.id;
    setSwipeDirection(null);
    setSwipeProgress(0);
    setCommitCounts((counts) => new Map(counts).set(card.id, (counts.get(card.id) ?? 0) + 1));
    onCardSwipedRef.current(card as TCard, direction);
  }, []);

  const triggerSwipe = useCallback(
    (direction: SwipeDirection) => {
      const card = activeCardRef.current;
      if (exitingCardIdRef.current === card.id) return;

      if (reducedMotionRef.current) {
        commitCard(card, direction);
        return;
      }

      // Ratings can arrive before the dynamic AnimatedCard chunk attaches its handle.
      const handle = activeCardHandleRef.current;
      if (!handle) {
        commitCard(card, direction);
        return;
      }

      setSwipeDirection(direction);
      setSwipeProgress(1);
      handle.flyOut(direction);
    },
    [commitCard],
  );

  useImperativeHandle(ref, () => ({ triggerSwipe }), [triggerSwipe]);

  // The new instance can receive a rating before passive effects run.
  useLayoutEffect(() => {
    setSwipeDirection(null);
    setSwipeProgress(0);
    exitingCardIdRef.current = null;
    setActiveCardPhase({
      cardKey: activeKey,
      phase: initialPhaseForDisplayMode(displayMode),
    });
  }, [activeKey, displayMode]);

  useEffect(() => {
    function onKeyDown(event: KeyboardEvent) {
      // Holding a key could otherwise commit irreversible FSRS updates for the whole queue.
      if (event.repeat) return;
      const activeElement = document.activeElement;
      const tagName = activeElement?.tagName;
      if (tagName === "INPUT" || tagName === "TEXTAREA" || tagName === "SELECT") return;

      const directionByKey: Partial<Record<string, SwipeDirection>> = {
        ArrowLeft: "left",
        ArrowDown: "down",
        ArrowRight: "right",
      };
      const direction = directionByKey[event.key];
      if (!direction) return;
      event.preventDefault();
      triggerSwipe(direction);
    }

    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [triggerSwipe]);

  return (
    <div className="relative h-full w-full max-w-xl">
      <div role="status" aria-live="polite" className="sr-only">
        {displayMode === "FLIP_TO_REVEAL" && activeCardRevealed ? t("answerRevealed") : ""}
      </div>
      {cards.slice(0, 3).map((card, index) => (
        <div
          key={cardInstanceKey(card.id, commitCounts.get(card.id) ?? 0)}
          aria-hidden={index !== 0}
          className="absolute inset-0 transition-transform"
          style={{
            zIndex: 10 - index,
            transform: `translateY(${index * 10}px) scale(${1 - index * 0.035})`,
            opacity: index === 2 ? 0.72 : 1,
            pointerEvents: index === 0 ? "auto" : "none",
          }}
        >
          <SwipeCard
            card={card}
            isActive={index === 0}
            revealed={index === 0 ? activeCardRevealed : displayMode === "ALWAYS_VISIBLE"}
            onReveal={handleReveal}
            onSwipe={commitCard}
            onSwipeProgress={handleSwipeProgress}
            handleRef={index === 0 ? activeCardHandleRef : undefined}
          />
        </div>
      ))}
      <SwipeDirectionOverlay direction={swipeDirection} intensity={swipeProgress} />
    </div>
  );
}
