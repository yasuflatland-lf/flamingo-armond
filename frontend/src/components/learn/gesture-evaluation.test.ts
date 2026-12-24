import fc from "fast-check";
import { describe, expect, it } from "vitest";
import { evaluateSwipeGesture } from "./gesture-evaluation";

// Pinned on purpose: changing a threshold must fail these tests.
const DIRECTION_LOCK_PX = 14;
const HORIZONTAL_COMMIT_PX = 160;
const HORIZONTAL_COMMIT_VX = 0.9;
const HORIZONTAL_FLICK_MIN_PX = 40;

const base = {
  active: true,
  mx: 0,
  my: 0,
  vx: 0,
};

const px = fc.oneof(
  fc.integer({ min: -500, max: 500 }),
  // DOWN_COMMIT_PX is private to the module.
  fc
    .constantFrom(
      37,
      38,
      39,
      ...[DIRECTION_LOCK_PX, HORIZONTAL_FLICK_MIN_PX, HORIZONTAL_COMMIT_PX].flatMap((v) => [
        v,
        v + 1,
      ]),
    )
    .chain((v) => fc.constantFrom(v, -v)),
);
// fc.double samples mostly tiny magnitudes, so 100 runs can miss the velocity threshold.
const speed = fc.oneof(
  fc.integer({ min: 0, max: 300 }).map((n) => n / 100),
  fc.constantFrom(HORIZONTAL_COMMIT_VX, HORIZONTAL_COMMIT_VX + 0.01),
);
const gesture = fc.record({
  active: fc.boolean(),
  mx: px,
  my: px,
  vx: speed,
});
// The shared generator rarely combines a horizontal release with both commit and flick edges.
const horizontalGesture = fc.record({
  active: fc.constant(false),
  mx: fc
    .oneof(
      fc.integer({ min: DIRECTION_LOCK_PX + 1, max: 300 }),
      fc.constantFrom(
        HORIZONTAL_FLICK_MIN_PX,
        HORIZONTAL_FLICK_MIN_PX + 1,
        HORIZONTAL_COMMIT_PX,
        HORIZONTAL_COMMIT_PX + 1,
      ),
    )
    .chain((v) => fc.constantFrom(v, -v)),
  my: fc.integer({ min: -DIRECTION_LOCK_PX, max: DIRECTION_LOCK_PX }),
  vx: speed,
});
// The shared generator rarely hits the distance threshold on downward releases.
const downGesture = fc.record({
  active: fc.constant(false),
  mx: fc.integer({ min: -DIRECTION_LOCK_PX, max: DIRECTION_LOCK_PX }),
  my: fc.oneof(fc.integer({ min: DIRECTION_LOCK_PX + 1, max: 200 }), fc.constantFrom(37, 38, 39)),
  vx: speed,
});

describe("evaluateSwipeGesture — laws (property)", () => {
  it("reports no direction, zero progress and no commit inside the lock threshold", () => {
    const inside = fc.integer({ min: -DIRECTION_LOCK_PX, max: DIRECTION_LOCK_PX });
    fc.assert(
      fc.property(
        gesture,
        inside,
        // The negative tail covers upward drags beyond the lock threshold.
        fc.integer({ min: -500, max: DIRECTION_LOCK_PX }),
        (g, mx, my) => {
          const r = evaluateSwipeGesture({ ...g, mx, my });
          return r.direction === null && r.progress === 0 && !r.shouldSwipe;
        },
      ),
    );
  });

  it("keeps progress in [0, 1], never commits while active or without a direction, never goes sideways when the vertical travel is larger, and reaches sideways progress 1 exactly at HORIZONTAL_COMMIT_PX", () => {
    fc.assert(
      fc.property(gesture, (g) => {
        const r = evaluateSwipeGesture(g);
        const noCommit = g.active || r.direction === null;
        const x = Math.abs(g.mx);
        const y = Math.abs(g.my);
        const sideways = r.direction === "left" || r.direction === "right";
        const reachedThreshold = x >= HORIZONTAL_COMMIT_PX;
        return (
          r.progress >= 0 &&
          r.progress <= 1 &&
          !(noCommit && r.shouldSwipe) &&
          !(y > x && sideways) &&
          (!sideways || (r.progress === 1) === reachedThreshold)
        );
      }),
    );
  });

  it("is mirror-symmetric: mx -> -mx swaps left and right with the same progress and commit", () => {
    const flip = { left: "right", right: "left", down: "down" } as const;
    fc.assert(
      fc.property(gesture, (g) => {
        const a = evaluateSwipeGesture(g);
        const b = evaluateSwipeGesture({ ...g, mx: -g.mx });
        return (
          (a.direction === null ? null : flip[a.direction]) === b.direction &&
          a.progress === b.progress &&
          a.shouldSwipe === b.shouldSwipe
        );
      }),
    );
  });

  it("commits a released horizontal swipe iff travel > COMMIT_PX or a flick (travel > FLICK_MIN_PX and vx > COMMIT_VX)", () => {
    fc.assert(
      fc.property(horizontalGesture, (g) => {
        const r = evaluateSwipeGesture(g);
        if (r.direction !== "left" && r.direction !== "right") return false;
        const x = Math.abs(g.mx);
        const flick = x > HORIZONTAL_FLICK_MIN_PX && g.vx > HORIZONTAL_COMMIT_VX;
        return r.shouldSwipe === (x > HORIZONTAL_COMMIT_PX || flick);
      }),
    );
  });

  it("commits a released down swipe exactly when its progress is 1, whatever the velocity", () => {
    fc.assert(
      fc.property(downGesture, (g) => {
        const r = evaluateSwipeGesture(g);
        if (r.direction !== "down") return false;
        return r.shouldSwipe === (r.progress === 1);
      }),
    );
  });

  it("never commits a down release shorter than 38px (property)", () => {
    fc.assert(
      fc.property(
        fc.record({
          active: fc.constant(false),
          mx: fc.integer({ min: -14, max: 14 }),
          my: fc.integer({ min: 15, max: 37 }),
          vx: speed,
        }),
        (g) => !evaluateSwipeGesture(g).shouldSwipe,
      ),
    );
  });
});

describe("evaluateSwipeGesture — direction locking (jitter suppression)", () => {
  it("locks 'right' once movement exceeds DIRECTION_LOCK_PX", () => {
    const r = evaluateSwipeGesture({ ...base, mx: DIRECTION_LOCK_PX + 2 });
    expect(r.direction).toBe("right");
    expect(r.progress).toBeGreaterThan(0);
  });

  it("locks 'down' for positive my above the lock threshold", () => {
    const r = evaluateSwipeGesture({ ...base, my: DIRECTION_LOCK_PX + 2 });
    expect(r.direction).toBe("down");
  });

  it("DIRECTION_LOCK_PX is at least 12 (jitter suppression)", () => {
    expect(DIRECTION_LOCK_PX).toBeGreaterThanOrEqual(12);
  });
});

describe("evaluateSwipeGesture — horizontal commit threshold (premature commit suppression)", () => {
  it("commits a horizontal swipe at HORIZONTAL_COMMIT_PX", () => {
    const r = evaluateSwipeGesture({
      ...base,
      active: false,
      mx: HORIZONTAL_COMMIT_PX + 1,
      vx: 0,
    });
    expect(r.shouldSwipe).toBe(true);
    expect(r.direction).toBe("right");
  });

  it("HORIZONTAL_COMMIT_PX is at least 150 (longer swipe required)", () => {
    expect(HORIZONTAL_COMMIT_PX).toBeGreaterThanOrEqual(150);
  });

  it("HORIZONTAL_COMMIT_VX is at least 0.8 (no accidental light-flick commits)", () => {
    expect(HORIZONTAL_COMMIT_VX).toBeGreaterThanOrEqual(0.8);
  });
});

describe("evaluateSwipeGesture — flick path (high velocity, mid distance)", () => {
  it("commits via flick when distance >= HORIZONTAL_FLICK_MIN_PX AND vx > HORIZONTAL_COMMIT_VX", () => {
    const r = evaluateSwipeGesture({
      ...base,
      active: false,
      mx: HORIZONTAL_FLICK_MIN_PX + 5,
      vx: HORIZONTAL_COMMIT_VX + 0.1,
    });
    expect(r.shouldSwipe).toBe(true);
  });

  it("does NOT commit via flick when distance is below HORIZONTAL_FLICK_MIN_PX even at very high velocity", () => {
    const r = evaluateSwipeGesture({
      ...base,
      active: false,
      mx: HORIZONTAL_FLICK_MIN_PX - 10,
      vx: 2.0,
    });
    expect(r.shouldSwipe).toBe(false);
  });

  it("HORIZONTAL_FLICK_MIN_PX is at least 30 (no twitch commits)", () => {
    expect(HORIZONTAL_FLICK_MIN_PX).toBeGreaterThanOrEqual(30);
  });
});

describe("evaluateSwipeGesture — down commit at 1 cm", () => {
  it("does not commit at 37px", () => {
    const r = evaluateSwipeGesture({ ...base, active: false, my: 37 });
    expect(r.shouldSwipe).toBe(false);
    expect(r.direction).toBe("down");
  });

  it("commits at 38px", () => {
    const r = evaluateSwipeGesture({ ...base, active: false, my: 38 });
    expect(r.shouldSwipe).toBe(true);
    expect(r.progress).toBe(1);
  });

  it("does not commit while the drag is still active", () => {
    const r = evaluateSwipeGesture({ ...base, active: true, my: 200 });
    expect(r.shouldSwipe).toBe(false);
  });
});
