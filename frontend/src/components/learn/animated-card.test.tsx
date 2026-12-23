// @vitest-environment happy-dom

import { Controller } from "@react-spring/web";
import { act, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { createRef, StrictMode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { AnimatedCard, type AnimatedCardHandle } from "./animated-card";
import type { SwipeCardData } from "./swipe-card";

function stubMatchMedia(reducedMotion: boolean) {
  Object.defineProperty(window, "matchMedia", {
    writable: true,
    configurable: true,
    value: vi.fn().mockImplementation((query: string) => ({
      matches: query.includes("prefers-reduced-motion") ? reducedMotion : false,
      media: query,
      onchange: null,
      addEventListener: vi.fn(),
      removeEventListener: vi.fn(),
      addListener: vi.fn(),
      removeListener: vi.fn(),
      dispatchEvent: vi.fn(),
    })),
  });
}

beforeEach(() => {
  stubMatchMedia(false);
  Object.defineProperty(window, "innerWidth", { configurable: true, value: 1024 });
  Object.defineProperty(window, "innerHeight", { configurable: true, value: 768 });
});

afterEach(() => {
  vi.restoreAllMocks();
});

const CARD: SwipeCardData = {
  id: "card-1",
  front: "Hello",
  back: "Hola",
  cefrLevel: null,
  userCardState: { due: "2026-04-30T00:00:00Z", state: 0 },
  cardgroupId: "cg-1",
};

function getCard() {
  return screen.getByTestId("swipe-card");
}

function revealedProps() {
  return { revealed: true, onReveal: vi.fn() };
}

// Synchronous spring completion can hide a dropped commit, so inspect controller calls.
function spyControllerStart() {
  const calls: Array<{ x: unknown; hasConfig: boolean }> = [];
  const original = Controller.prototype.start;
  vi.spyOn(Controller.prototype, "start").mockImplementation(function (
    this: Controller,
    ...args: Parameters<typeof original>
  ) {
    const [props] = args;
    if (props && typeof props === "object" && !Array.isArray(props)) {
      const record = props as { x?: unknown; config?: unknown };
      calls.push({ x: record.x, hasConfig: Boolean(record.config) });
    }
    return original.apply(this, args);
  });
  return calls;
}

// With pointer capture disabled, @use-gesture listens for moves and releases on window.
function fireCommittingSwipeRight(element: Element) {
  const startX = 100;
  const startY = 300;
  fireEvent.pointerDown(element, {
    pointerId: 1,
    clientX: startX,
    clientY: startY,
    buttons: 1,
    bubbles: true,
  });
  for (const dx of [40, 120, 220]) {
    fireEvent.pointerMove(window, {
      pointerId: 1,
      clientX: startX + dx,
      clientY: startY,
      buttons: 1,
      bubbles: true,
    });
  }
  fireEvent.pointerUp(window, {
    pointerId: 1,
    clientX: startX + 220,
    clientY: startY,
    bubbles: true,
  });
}

function fireCommittingSwipeDown(element: Element) {
  const startX = 100;
  const startY = 100;
  fireEvent.pointerDown(element, {
    pointerId: 1,
    clientX: startX,
    clientY: startY,
    buttons: 1,
    bubbles: true,
  });
  for (const dy of [40, 120, 220]) {
    fireEvent.pointerMove(window, {
      pointerId: 1,
      clientX: startX,
      clientY: startY + dy,
      buttons: 1,
      bubbles: true,
    });
  }
  fireEvent.pointerUp(window, {
    pointerId: 1,
    clientX: startX,
    clientY: startY + 220,
    bubbles: true,
  });
}

function fireDownDrag(element: Element, distance: number) {
  fireEvent.pointerDown(element, {
    pointerId: 1,
    clientX: 100,
    clientY: 100,
    buttons: 1,
    bubbles: true,
  });
  fireEvent.pointerMove(window, {
    pointerId: 1,
    clientX: 100,
    clientY: 100 + distance,
    buttons: 1,
    bubbles: true,
  });
  fireEvent.pointerUp(window, {
    pointerId: 1,
    clientX: 100,
    clientY: 100 + distance,
    bubbles: true,
  });
}

function fireReGrab(element: Element) {
  fireEvent.pointerDown(element, {
    pointerId: 2,
    clientX: 500,
    clientY: 300,
    buttons: 1,
    bubbles: true,
  });
  fireEvent.pointerMove(window, {
    pointerId: 2,
    clientX: 520,
    clientY: 300,
    buttons: 1,
    bubbles: true,
  });
  fireEvent.pointerUp(window, {
    pointerId: 2,
    clientX: 520,
    clientY: 300,
    bubbles: true,
  });
}

describe("<AnimatedCard> — front-only reveal phase", () => {
  it("clicking the front-only active card reveals without rating", () => {
    const onReveal = vi.fn();
    const onSwipe = vi.fn();
    render(
      <AnimatedCard card={CARD} isActive revealed={false} onReveal={onReveal} onSwipe={onSwipe} />,
    );

    fireEvent.click(getCard());

    expect(onReveal).toHaveBeenCalledTimes(1);
    expect(onSwipe).not.toHaveBeenCalled();
  });

  it("allows rating swipes while the active card is front-only (reveal is optional)", async () => {
    const onSwipe = vi.fn();
    render(
      <AnimatedCard card={CARD} isActive revealed={false} onReveal={vi.fn()} onSwipe={onSwipe} />,
    );

    await act(async () => {
      fireCommittingSwipeDown(getCard());
    });

    await waitFor(
      () => {
        expect(onSwipe).toHaveBeenCalledTimes(1);
      },
      { timeout: 2000 },
    );
    expect(onSwipe).toHaveBeenCalledWith(CARD, "down");
  });
});

describe("<AnimatedCard> — committing gesture commits exactly once", () => {
  it("a committing rightward swipe fires onSwipe exactly once with the right direction", async () => {
    const onSwipe = vi.fn();
    render(<AnimatedCard card={CARD} isActive onSwipe={onSwipe} {...revealedProps()} />);

    await act(async () => {
      fireCommittingSwipeRight(getCard());
    });

    await waitFor(
      () => {
        expect(onSwipe).toHaveBeenCalledTimes(1);
      },
      { timeout: 2000 },
    );
    expect(onSwipe).toHaveBeenCalledWith(CARD, "right");
  });

  it("does not commit when the swipe falls short of the threshold (snaps back)", async () => {
    const onSwipe = vi.fn();
    render(<AnimatedCard card={CARD} isActive onSwipe={onSwipe} {...revealedProps()} />);

    await act(async () => {
      const el = getCard();
      fireEvent.pointerDown(el, {
        pointerId: 1,
        clientX: 100,
        clientY: 300,
        buttons: 1,
        bubbles: true,
      });
      // Synchronous fireEvent calls inflate velocity enough to trigger a flick on longer drags.
      fireEvent.pointerMove(window, {
        pointerId: 1,
        clientX: 118,
        clientY: 300,
        buttons: 1,
        bubbles: true,
      });
      fireEvent.pointerMove(window, {
        pointerId: 1,
        clientX: 130,
        clientY: 300,
        buttons: 1,
        bubbles: true,
      });
      fireEvent.pointerUp(window, {
        pointerId: 1,
        clientX: 130,
        clientY: 300,
        bubbles: true,
      });
    });

    await new Promise((resolve) => setTimeout(resolve, 300));
    expect(onSwipe).not.toHaveBeenCalled();
  });

  it("does not rate Hard when a short downward drag is released while still moving", async () => {
    const onSwipe = vi.fn();
    render(<AnimatedCard card={CARD} isActive onSwipe={onSwipe} {...revealedProps()} />);

    await act(async () => {
      fireDownDrag(getCard(), 30);
    });

    await new Promise((resolve) => setTimeout(resolve, 300));
    expect(onSwipe).not.toHaveBeenCalled();
  });

  it("rates Hard once the card has travelled past 1 cm", async () => {
    const onSwipe = vi.fn();
    render(<AnimatedCard card={CARD} isActive onSwipe={onSwipe} {...revealedProps()} />);

    await act(async () => {
      fireDownDrag(getCard(), 60);
    });

    await waitFor(
      () => {
        expect(onSwipe).toHaveBeenCalledTimes(1);
      },
      { timeout: 2000 },
    );
    expect(onSwipe).toHaveBeenCalledWith(CARD, "down");
  });
});

describe("<AnimatedCard> — re-grab during fly-off must not interrupt the exit", () => {
  it("issues no spring-reset api.start after the fly-off begins", async () => {
    const calls = spyControllerStart();
    const onSwipe = vi.fn();
    render(<AnimatedCard card={CARD} isActive onSwipe={onSwipe} {...revealedProps()} />);

    // A synchronous re-grab makes the reset check independent of spring timing.
    act(() => {
      fireCommittingSwipeRight(getCard());
      fireReGrab(getCard());
    });

    // The config identifies the fly-off regardless of swipe direction.
    const flyOffIndex = calls.findIndex((call) => call.hasConfig);
    expect(flyOffIndex).toBeGreaterThanOrEqual(0);

    const afterFlyOff = calls.slice(flyOffIndex + 1);
    expect(afterFlyOff.some((call) => call.x === 0)).toBe(false);

    // Spring completion can take longer under parallel test load.
    await waitFor(
      () => {
        expect(onSwipe).toHaveBeenCalledTimes(1);
      },
      { timeout: 2000 },
    );
    expect(onSwipe).toHaveBeenCalledWith(CARD, "right");
  });
});

describe("<AnimatedCard> — a re-render must not re-apply the spring initializer", () => {
  it("issues no initializer re-apply (config-carrying start) when a resting card re-renders", () => {
    const calls = spyControllerStart();
    const onSwipe = vi.fn();
    const { rerender } = render(
      <AnimatedCard card={CARD} isActive onSwipe={onSwipe} {...revealedProps()} />,
    );
    rerender(<AnimatedCard card={CARD} isActive onSwipe={vi.fn()} {...revealedProps()} />);
    expect(calls.some((call) => call.hasConfig && call.x !== undefined)).toBe(false);
  });
});

describe("<AnimatedCard> — reveal flip is a half-turn with ease-in", () => {
  // The flip direction is tuned visually, so either sign is valid.
  it("drives the reveal flip a half-turn (±180) carrying a fixed-duration ease-in", () => {
    const flipCalls: Array<{ rotateY: unknown; hasDuration: boolean }> = [];
    const original = Controller.prototype.start;
    vi.spyOn(Controller.prototype, "start").mockImplementation(function (
      this: Controller,
      ...args: Parameters<typeof original>
    ) {
      const [props] = args;
      if (props && typeof props === "object" && !Array.isArray(props)) {
        const record = props as { rotateY?: unknown; config?: { duration?: unknown } };
        if ("rotateY" in record) {
          flipCalls.push({
            rotateY: record.rotateY,
            hasDuration: Boolean(record.config?.duration),
          });
        }
      }
      return original.apply(this, args);
    });

    render(<AnimatedCard card={CARD} isActive onSwipe={vi.fn()} {...revealedProps()} />);

    expect(
      flipCalls.some((call) => (call.rotateY === 180 || call.rotateY === -180) && call.hasDuration),
    ).toBe(true);
  });
});

describe("<AnimatedCard> — fly-off spring rejection still commits", () => {
  it("commits anyway (and warns) when the fly-off spring rejects on a teardown race", async () => {
    const warnSpy = vi.spyOn(console, "warn").mockImplementation(() => {});
    const original = Controller.prototype.start;
    vi.spyOn(Controller.prototype, "start").mockImplementation(function (
      this: Controller,
      ...args: Parameters<typeof original>
    ) {
      const [props] = args;
      if (props && typeof props === "object" && !Array.isArray(props) && "config" in props) {
        return Promise.reject(new Error("frozen SpringValue")) as ReturnType<typeof original>;
      }
      return original.apply(this, args);
    });

    const onSwipe = vi.fn();
    const handleRef = createRef<AnimatedCardHandle | null>();
    render(
      <AnimatedCard
        card={CARD}
        isActive
        onSwipe={onSwipe}
        handleRef={handleRef}
        {...revealedProps()}
      />,
    );

    act(() => {
      handleRef.current?.flyOut("right");
    });

    await waitFor(
      () => {
        expect(onSwipe).toHaveBeenCalledTimes(1);
      },
      { timeout: 2000 },
    );
    expect(onSwipe).toHaveBeenCalledWith(CARD, "right");
    expect(warnSpy).toHaveBeenCalled();
  });
});

describe("<AnimatedCard> — unmount during fly-off", () => {
  it.each(["finishes", "rejects"])(
    "skips the swipe when the pending fly-off %s after unmount",
    async (outcome) => {
      const warnSpy = vi.spyOn(console, "warn").mockImplementation(() => {});
      const original = Controller.prototype.start;
      let resolve!: (result: Awaited<ReturnType<typeof original>>) => void;
      let reject!: (error: Error) => void;
      const pending = new Promise<Awaited<ReturnType<typeof original>>>((res, rej) => {
        resolve = res;
        reject = rej;
      });
      const startSpy = vi.spyOn(Controller.prototype, "start").mockImplementation(function (
        this: Controller,
        ...args: Parameters<typeof original>
      ) {
        const [props] = args;
        if (
          props &&
          typeof props === "object" &&
          !Array.isArray(props) &&
          "x" in props &&
          props.x === window.innerWidth
        ) {
          return pending;
        }
        return original.apply(this, args);
      });

      const onSwipe = vi.fn();
      const handleRef = createRef<AnimatedCardHandle | null>();
      const { unmount } = render(
        <AnimatedCard
          card={CARD}
          isActive
          onSwipe={onSwipe}
          handleRef={handleRef}
          {...revealedProps()}
        />,
      );

      act(() => {
        handleRef.current?.flyOut("right");
      });
      expect(startSpy).toHaveBeenCalledWith(expect.objectContaining({ x: window.innerWidth }));
      expect(onSwipe).not.toHaveBeenCalled();

      unmount();

      await act(async () => {
        if (outcome === "finishes") {
          resolve({ value: {}, finished: true, cancelled: false });
        } else {
          reject(new Error("frozen SpringValue"));
        }
      });

      expect(onSwipe).not.toHaveBeenCalled();
      expect(warnSpy).toHaveBeenCalledTimes(outcome === "finishes" ? 0 : 1);
    },
  );
});

describe("<AnimatedCard> — reduced motion", () => {
  it("renders the revealed face without a rotateY rotator", () => {
    stubMatchMedia(true);
    const onSwipe = vi.fn();

    render(
      <AnimatedCard card={CARD} isActive revealed={true} onReveal={vi.fn()} onSwipe={onSwipe} />,
    );

    expect(screen.queryByTestId("swipe-card-rotator")).not.toBeInTheDocument();
    expect(screen.getByText("Hola")).toBeInTheDocument();
  });

  it("commits synchronously without driving a fly-off spring", () => {
    stubMatchMedia(true);
    const calls = spyControllerStart();
    const onSwipe = vi.fn();
    const handleRef = createRef<AnimatedCardHandle | null>();

    render(
      <AnimatedCard
        card={CARD}
        isActive
        onSwipe={onSwipe}
        handleRef={handleRef}
        {...revealedProps()}
      />,
    );

    act(() => {
      handleRef.current?.flyOut("left");
    });

    expect(onSwipe).toHaveBeenCalledTimes(1);
    expect(onSwipe).toHaveBeenCalledWith(CARD, "left");
    expect(calls.some((call) => call.hasConfig && call.x !== undefined)).toBe(false);
  });
});

describe("<AnimatedCard> — double-exit guard", () => {
  it("a second flyOut before the first settles does not double-commit", async () => {
    const onSwipe = vi.fn();
    const handleRef = createRef<AnimatedCardHandle | null>();

    render(
      <AnimatedCard
        card={CARD}
        isActive
        onSwipe={onSwipe}
        handleRef={handleRef}
        {...revealedProps()}
      />,
    );

    act(() => {
      handleRef.current?.flyOut("right");
      handleRef.current?.flyOut("left");
    });

    await waitFor(
      () => {
        expect(onSwipe).toHaveBeenCalledTimes(1);
      },
      { timeout: 2000 },
    );
    expect(onSwipe).toHaveBeenCalledWith(CARD, "right");
  });
});

describe("<AnimatedCard> — React StrictMode double-mount", () => {
  it("fires onSwipe exactly once after a committing swipe when wrapped in StrictMode", async () => {
    const onSwipe = vi.fn();

    render(
      <StrictMode>
        <AnimatedCard card={CARD} isActive onSwipe={onSwipe} {...revealedProps()} />
      </StrictMode>,
    );

    await act(async () => {
      fireCommittingSwipeRight(getCard());
    });

    await waitFor(
      () => {
        expect(onSwipe).toHaveBeenCalledTimes(1);
      },
      { timeout: 2000 },
    );
    expect(onSwipe).toHaveBeenCalledWith(CARD, "right");
  });
});

describe("<AnimatedCard> — CEFR badge does not duplicate across the flipped faces", () => {
  it("renders exactly one CEFR badge when revealed (no mirrored backface duplicate)", () => {
    render(
      <AnimatedCard
        card={{ ...CARD, cefrLevel: "C2" }}
        isActive
        onSwipe={vi.fn()}
        {...revealedProps()}
      />,
    );

    expect(screen.getAllByLabelText("CEFR level C2")).toHaveLength(1);
  });

  it("renders the badge once even when the card is front-only (not yet revealed)", () => {
    render(
      <AnimatedCard
        card={{ ...CARD, cefrLevel: "C2" }}
        isActive
        revealed={false}
        onReveal={vi.fn()}
        onSwipe={vi.fn()}
      />,
    );

    expect(screen.getAllByLabelText("CEFR level C2")).toHaveLength(1);
  });

  it("renders no CEFR badge when the card has no level (null)", () => {
    render(
      <AnimatedCard
        card={{ ...CARD, cefrLevel: null }}
        isActive
        onSwipe={vi.fn()}
        {...revealedProps()}
      />,
    );

    expect(screen.queryByLabelText(/CEFR level/)).toBeNull();
  });
});
