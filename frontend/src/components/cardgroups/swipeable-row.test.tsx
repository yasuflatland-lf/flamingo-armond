// @vitest-environment happy-dom
import { readFileSync } from "node:fs";
import { act, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { createRef } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { SwipeableRow, type SwipeableRowHandle } from "./swipeable-row";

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

  // The test DOM does not compute layout, so stub the width for deterministic swipe thresholds.
  Object.defineProperty(HTMLElement.prototype, "offsetWidth", {
    configurable: true,
    get() {
      return 300;
    },
  });
});

afterEach(() => {
  vi.restoreAllMocks();
  Object.defineProperty(HTMLElement.prototype, "offsetWidth", {
    configurable: true,
    get() {
      return 0;
    },
  });
});

// With @use-gesture/react pointer capture disabled, move and up listeners attach to window after pointerdown.
function getSwipeTarget() {
  return screen.getByTestId("swipeable-row");
}

function offsetX() {
  return Number(getSwipeTarget().style.transform.match(/translate3d\(([^,]+)px/)?.[1] ?? 0);
}

function dragWithoutRelease(element: Element, deltaX: number, deltaY = 0) {
  const startX = 250;
  const startY = 100;
  const endX = startX + deltaX;
  const endY = startY + deltaY;

  fireEvent.pointerDown(element, {
    pointerId: 1,
    clientX: startX,
    clientY: startY,
    buttons: 1,
    bubbles: true,
  });

  fireEvent.pointerMove(window, {
    pointerId: 1,
    clientX: startX + deltaX / 2,
    clientY: startY + deltaY / 2,
    buttons: 1,
    bubbles: true,
  });

  fireEvent.pointerMove(window, {
    pointerId: 1,
    clientX: endX,
    clientY: endY,
    buttons: 1,
    bubbles: true,
  });

  return { endX, endY };
}

function simulateSwipe(element: Element, deltaX: number, deltaY = 0) {
  const { endX, endY } = dragWithoutRelease(element, deltaX, deltaY);
  fireEvent.pointerUp(window, {
    pointerId: 1,
    clientX: endX,
    clientY: endY,
    bubbles: true,
  });
}

describe("<SwipeableRow>", () => {
  it("renders children inside the swipeable layer", () => {
    render(
      <SwipeableRow onDelete={vi.fn()}>
        <span>Card front</span>
      </SwipeableRow>,
    );
    expect(screen.getByText("Card front")).toBeInTheDocument();
    expect(screen.getByTestId("swipeable-row")).toBeInTheDocument();
  });

  it("≥40% release → onDelete fires", async () => {
    const onDelete = vi.fn();
    render(
      <SwipeableRow onDelete={onDelete}>
        <span>Card</span>
      </SwipeableRow>,
    );

    await act(async () => {
      simulateSwipe(getSwipeTarget(), -130);
    });

    await waitFor(() => {
      expect(onDelete).toHaveBeenCalledTimes(1);
    });
  });

  it("<40% release → onDelete not called and row snaps back", async () => {
    const onDelete = vi.fn();
    render(
      <SwipeableRow onDelete={onDelete}>
        <span>Card</span>
      </SwipeableRow>,
    );

    const { endX, endY } = dragWithoutRelease(getSwipeTarget(), -100);
    await waitFor(() => {
      expect(offsetX()).toBeLessThan(0);
    });

    await act(async () => {
      fireEvent.pointerUp(window, { pointerId: 1, clientX: endX, clientY: endY, bubbles: true });
    });

    await waitFor(() => {
      expect(offsetX()).toBe(0);
    });
    expect(onDelete).not.toHaveBeenCalled();
  });

  it("vertical drag (|mx| < |my|) → no-op; onDelete not called", async () => {
    const onDelete = vi.fn();
    render(
      <SwipeableRow onDelete={onDelete}>
        <span>Card</span>
      </SwipeableRow>,
    );

    await act(async () => {
      simulateSwipe(getSwipeTarget(), -200, -300);
    });
    await act(async () => {
      await new Promise((resolve) => setTimeout(resolve, 1000));
    });

    expect(onDelete).not.toHaveBeenCalled();
    expect(offsetX()).toBe(0);
  });

  it("disabled → gesture is cancelled; onDelete not called", async () => {
    const onDelete = vi.fn();
    render(
      <SwipeableRow onDelete={onDelete} disabled>
        <span>Card</span>
      </SwipeableRow>,
    );

    await act(async () => {
      simulateSwipe(getSwipeTarget(), -200);
    });

    expect(onDelete).not.toHaveBeenCalled();
  });

  it("useReducedMotion() === true → children rendered directly, no SwipeableRow wrapper", () => {
    stubMatchMedia(true);

    render(
      <SwipeableRow onDelete={vi.fn()}>
        <span>Reduced motion card</span>
      </SwipeableRow>,
    );

    expect(screen.getByText("Reduced motion card")).toBeInTheDocument();
    expect(screen.queryByTestId("swipeable-row")).not.toBeInTheDocument();
    expect(screen.queryByTestId("swipeable-row-container")).not.toBeInTheDocument();
  });

  it("useReducedMotion() === true → swipe events do not trigger onDelete", () => {
    stubMatchMedia(true);

    const onDelete = vi.fn();
    const { container } = render(
      <SwipeableRow onDelete={onDelete}>
        <span>Card</span>
      </SwipeableRow>,
    );

    act(() => {
      simulateSwipe(container.firstElementChild ?? container, -200);
    });

    expect(onDelete).not.toHaveBeenCalled();
  });

  it("renders the reveal layer with a destructive background and Trash icon", () => {
    const { container } = render(
      <SwipeableRow onDelete={vi.fn()}>
        <span>Card front</span>
      </SwipeableRow>,
    );

    const revealLayer = container.querySelector(".bg-destructive");
    expect(revealLayer).toBeInTheDocument();

    const trashIcon = revealLayer?.querySelector("svg");
    expect(trashIcon).not.toBeNull();
  });

  it("does not render the reveal layer when reduced-motion is on", () => {
    stubMatchMedia(true);

    const { container } = render(
      <SwipeableRow onDelete={vi.fn()}>
        <span>Card front</span>
      </SwipeableRow>,
    );

    expect(container.querySelector(".bg-destructive")).not.toBeInTheDocument();
    expect(container.querySelector("svg")).not.toBeInTheDocument();
  });

  it("close() imperative handle → snaps row back to x=0 without calling onDelete", async () => {
    const onDelete = vi.fn();
    const ref = createRef<SwipeableRowHandle>();

    render(
      <SwipeableRow ref={ref} onDelete={onDelete}>
        <span>Card</span>
      </SwipeableRow>,
    );

    const { endX, endY } = dragWithoutRelease(getSwipeTarget(), -100);
    await waitFor(() => {
      expect(offsetX()).toBeLessThan(0);
    });

    expect(onDelete).not.toHaveBeenCalled();

    act(() => {
      ref.current?.close();
    });

    await waitFor(() => {
      expect(offsetX()).toBe(0);
    });
    expect(ref.current).not.toBeNull();
    expect(onDelete).not.toHaveBeenCalled();

    fireEvent.pointerUp(window, { pointerId: 1, clientX: endX, clientY: endY, bubbles: true });
  });
});

describe("SwipeableRow source — static regression guard", () => {
  it("does not reintroduce the half-open reveal state", () => {
    const source = readFileSync(require.resolve("./swipeable-row.tsx"), "utf-8");
    expect(source).not.toMatch(/HALF_OPEN_THRESHOLD/);
    expect(source).not.toMatch(/setIsHalfOpen/);
    expect(source).not.toMatch(/ACTION_WIDTH/);
    expect(source).not.toMatch(/data-testid="swipe-delete-button"/);
  });
});
