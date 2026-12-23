"use client";

import { animated, easings, useSpring, useSpringRef } from "@react-spring/web";
import { useDrag } from "@use-gesture/react";
import { type RefObject, useCallback, useEffect, useImperativeHandle, useRef } from "react";
import { useReducedMotion } from "@/lib/use-reduced-motion";
import { CefrBadge } from "./cefr-badge";
import { evaluateSwipeGesture } from "./gesture-evaluation";
import type { SwipeCardData } from "./swipe-card";
import { CardContent } from "./swipe-card";
import type { SwipeDirection } from "./types";

// Small pointer movements on touch can trigger a drag and make the card jitter.
const USE_GESTURE_THRESHOLD = 12;

// A fixed duration keeps commit timing predictable while allowing the spring to paint.
const FLY_OFF_DURATION_MS = 200;

// The default spring slows at the end, but the flip needs to finish with a snap.
const FLIP_DEGREES = -180;
const FLIP_DURATION_MS = 500;

export type AnimatedCardHandle = {
  flyOut: (direction: SwipeDirection) => void;
};

type Props = {
  card: SwipeCardData;
  isActive: boolean;
  revealed: boolean;
  onReveal: () => void;
  onSwipe: (card: SwipeCardData, direction: SwipeDirection) => void;
  onSwipeProgress?: (direction: SwipeDirection | null, progress: number) => void;
  // next/dynamic with SSR disabled consumes React's ref for its own retry handle.
  handleRef?: RefObject<AnimatedCardHandle | null>;
};

export function AnimatedCard({
  card,
  isActive,
  revealed,
  onReveal,
  onSwipe,
  onSwipeProgress,
  handleRef,
}: Props) {
  const reducedMotion = useReducedMotion();

  // Without an explicit ref, react-spring reapplies the initializer on render,
  // interrupting the fly-off and leaving exitingRef latched.
  const api = useSpringRef();
  const [{ x, y, rotate, rotateY, scale }] = useSpring(() => ({
    x: 0,
    y: 0,
    rotate: 0,
    rotateY: revealed && !reducedMotion ? FLIP_DEGREES : 0,
    scale: 1,
    config: { tension: 520, friction: 38 },
    ref: api,
  }));

  // Another gesture or an unmount can occur before the spring settles.
  const exitingRef = useRef(false);
  const mountedRef = useRef(true);
  useEffect(() => {
    // StrictMode runs cleanup between setups, which can suppress the deferred commit.
    mountedRef.current = true;
    return () => {
      mountedRef.current = false;
    };
  }, []);

  // Media query changes would otherwise rebind the gesture and imperative handlers.
  const reducedMotionRef = useRef(reducedMotion);
  useEffect(() => {
    reducedMotionRef.current = reducedMotion;
    void api.start({
      rotateY: revealed && !reducedMotion ? FLIP_DEGREES : 0,
      immediate: reducedMotion,
      config: { duration: FLIP_DURATION_MS, easing: easings.easeInQuart },
    });
  }, [api, reducedMotion, revealed]);

  const runExit = useCallback(
    (direction: SwipeDirection) => {
      if (exitingRef.current) return;
      exitingRef.current = true;

      if (reducedMotionRef.current) {
        onSwipe(card, direction);
        return;
      }

      let flyX = 0;
      let flyY = 0;
      let flyRotate = 0;
      switch (direction) {
        case "left":
          flyX = -window.innerWidth;
          flyRotate = -16;
          break;
        case "right":
          flyX = window.innerWidth;
          flyRotate = 16;
          break;
        case "down":
          flyY = window.innerHeight;
          break;
      }

      // Committing earlier would unmount the card before the fly-off paints.
      void Promise.all(
        api.start({
          x: flyX,
          y: flyY,
          rotate: flyRotate,
          scale: 0.92,
          immediate: false,
          config: { duration: FLY_OFF_DURATION_MS },
        }),
      )
        .then((results) => {
          if (mountedRef.current && results.every((result) => result.finished)) {
            onSwipe(card, direction);
          }
        })
        .catch((error) => {
          // Teardown can freeze a SpringValue and reject the animation.
          // Skipping the commit would strand the card in the deck.
          console.warn("[learn] fly-off spring rejected; committing anyway:", error);
          if (mountedRef.current) {
            onSwipe(card, direction);
          }
        });
    },
    [api, card, onSwipe],
  );

  const flyOut = useCallback(
    (direction: SwipeDirection) => {
      runExit(direction);
    },
    [runExit],
  );

  useImperativeHandle(handleRef, () => ({ flyOut }), [flyOut]);

  const revealCard = useCallback(() => {
    if (!isActive || revealed || exitingRef.current) return;
    onReveal();
  }, [isActive, onReveal, revealed]);

  const bind = useDrag(
    ({ active, movement: [mx, my], velocity: [vx] }) => {
      // A re-grab can reset the spring mid-flight and cancel the deferred commit.
      if (!isActive || exitingRef.current) return;

      const { direction, progress, shouldSwipe } = evaluateSwipeGesture({
        active,
        mx,
        my,
        vx,
      });
      onSwipeProgress?.(active ? direction : null, active ? progress : 0);

      if (shouldSwipe && direction) {
        runExit(direction);
        return;
      }

      // Immediate tracking avoids pointer lag, but immediate scaling causes a visible jump.
      api.start({
        x: active ? mx : 0,
        y: active ? Math.max(my, -40) : 0,
        rotate: active ? mx / 16 : 0,
        scale: active ? 1.02 : 1,
        immediate: (key) => active && key !== "scale",
      });
    },
    {
      axis: undefined,
      filterTaps: true,
      pointer: { capture: false },
      rubberband: true,
      threshold: USE_GESTURE_THRESHOLD,
    },
  );

  return (
    <animated.article
      {...bind()}
      className="absolute inset-0 touch-none select-none cursor-grab active:cursor-grabbing"
      aria-label={`Flashcard: ${card.front}`}
      data-testid="swipe-card"
      tabIndex={isActive ? 0 : -1}
      style={{
        x,
        y,
        rotate: rotate.to((value) => `${value}deg`),
        scale,
      }}
      onClick={revealCard}
      onKeyDown={(event) => {
        if (event.key !== " " && event.key !== "Enter") return;
        event.preventDefault();
        revealCard();
      }}
    >
      {reducedMotion ? (
        <CardContent card={card} revealed={revealed} />
      ) : (
        <animated.div
          className="relative h-full w-full [transform-style:preserve-3d]"
          data-testid="swipe-card-rotator"
          style={{
            transform: rotateY.to((value) => `rotateY(${value}deg)`),
          }}
        >
          <div className="absolute inset-0 [backface-visibility:hidden]">
            <CardContent card={card} revealed={false} />
          </div>
          {revealed && (
            <div className="absolute inset-0 [backface-visibility:hidden] [transform:rotateY(180deg)]">
              <CardContent card={card} revealed={true} />
            </div>
          )}
        </animated.div>
      )}
      {/* WebKit can show a mirrored badge through the hidden face of the rotator. */}
      <CefrBadge level={card.cefrLevel} />
    </animated.article>
  );
}
