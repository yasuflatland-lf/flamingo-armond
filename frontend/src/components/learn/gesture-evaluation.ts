import type { SwipeDirection } from "./types";

// Tiny movements would otherwise flash the overlay and make the scale jump.
export const DIRECTION_LOCK_PX = 14;

// A fast finger twitch can exceed the velocity threshold without an intentional swipe.
export const HORIZONTAL_COMMIT_PX = 160;
export const HORIZONTAL_COMMIT_VX = 0.9;
export const HORIZONTAL_FLICK_MIN_PX = 40;

// About 1 cm keeps rating Hard easy when unsure while guarding against accidental slips.
const DOWN_COMMIT_PX = 38;

export type GestureInput = {
  active: boolean;
  mx: number;
  my: number;
  vx: number;
};

export type GestureEvaluation = {
  direction: SwipeDirection | null;
  progress: number;
  shouldSwipe: boolean;
};

export function evaluateSwipeGesture({ active, mx, my, vx }: GestureInput): GestureEvaluation {
  const xAbs = Math.abs(mx);
  const yAbs = Math.abs(my);

  let direction: SwipeDirection | null = null;
  let progress = 0;

  if (xAbs >= yAbs && xAbs > DIRECTION_LOCK_PX) {
    direction = mx < 0 ? "left" : "right";
    progress = Math.min(xAbs / HORIZONTAL_COMMIT_PX, 1);
  } else if (my > DIRECTION_LOCK_PX) {
    direction = "down";
    progress = Math.min(my / DOWN_COMMIT_PX, 1);
  }

  const shouldSwipe =
    !active &&
    direction !== null &&
    ((direction === "down" && my >= DOWN_COMMIT_PX) ||
      (direction !== "down" &&
        (xAbs > HORIZONTAL_COMMIT_PX ||
          (xAbs > HORIZONTAL_FLICK_MIN_PX && vx > HORIZONTAL_COMMIT_VX))));

  return { direction, progress, shouldSwipe };
}
