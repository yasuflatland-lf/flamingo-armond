// @vitest-environment happy-dom
import { act, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { useFitText } from "./use-fit-text";

function Harness({
  text,
  max,
  min,
  maxLines,
}: {
  text: string;
  max: number;
  min: number;
  maxLines?: number;
}) {
  const { ref, fontPx } = useFitText<HTMLParagraphElement>(text, max, min, maxLines);
  // Checking the DOM alone could miss stale React state that would undo the resize on re-render.
  return (
    <p ref={ref} data-testid="fit" data-font-px={fontPx} style={{ fontSize: `${fontPx}px` }}>
      {text}
    </p>
  );
}

describe("useFitText — ResizeObserver absent (jsdom default)", () => {
  it("initializes fontPx to maxPx and does not throw when ResizeObserver is undefined", () => {
    expect(() => render(<Harness text="hello" max={48} min={20} />)).not.toThrow();
    expect(screen.getByTestId("fit")).toHaveStyle({ fontSize: "48px" });
  });
});

describe("useFitText — ResizeObserver present", () => {
  let observed: Element[];
  let disconnectCount: number;
  let capturedCallback: ResizeObserverCallback | null;

  class FakeResizeObserver {
    constructor(cb: ResizeObserverCallback) {
      capturedCallback = cb;
    }
    observe(el: Element) {
      observed.push(el);
    }
    unobserve() {}
    disconnect() {
      disconnectCount += 1;
    }
  }

  beforeEach(() => {
    observed = [];
    disconnectCount = 0;
    capturedCallback = null;
    vi.stubGlobal("ResizeObserver", FakeResizeObserver);
  });

  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it("observes the PARENT element, not the text element, to avoid a measure loop", () => {
    render(
      <div data-testid="parent">
        <Harness text="hello" max={48} min={20} />
      </div>,
    );

    const textEl = screen.getByTestId("fit");
    const parentEl = screen.getByTestId("parent");
    expect(observed).toContain(parentEl);
    expect(observed).not.toContain(textEl);
  });

  it("disconnects the observer on unmount (no leak)", () => {
    const { unmount } = render(<Harness text="hello" max={48} min={20} />);
    expect(disconnectCount).toBe(0);

    unmount();

    expect(disconnectCount).toBeGreaterThan(0);
  });

  it("re-fits (shrinks) when an observed resize reports a now-overflowing width", () => {
    render(<Harness text="cardiovascular" max={48} min={20} />);
    const el = screen.getByTestId("fit");
    expect(el).toHaveStyle({ fontSize: "48px" });

    Object.defineProperty(el, "clientWidth", { configurable: true, value: 100 });
    Object.defineProperty(el, "scrollWidth", { configurable: true, value: 200 });

    act(() => {
      capturedCallback?.([], {} as ResizeObserver);
    });

    expect(el).toHaveStyle({ fontSize: "24px" });
    expect(el).toHaveAttribute("data-font-px", "24");
  });

  it("shrinks the font so a multi-word phrase fits within maxLines (line-count fit)", () => {
    render(<Harness text="one two three four five" max={48} min={14} maxLines={2} />);
    const el = screen.getByTestId("fit");

    const W = 200;
    Object.defineProperty(el, "clientWidth", { configurable: true, value: W });
    Object.defineProperty(el, "scrollWidth", { configurable: true, value: 150 });
    // The mock uses 1.25 to match the fallback when computed line height is unavailable.
    Object.defineProperty(el, "scrollHeight", {
      configurable: true,
      get() {
        const fontPx = Number.parseFloat(el.style.fontSize) || 48;
        const lineCount = Math.ceil((12.5 * fontPx) / W);
        return lineCount * fontPx * 1.25;
      },
    });

    act(() => {
      capturedCallback?.([], {} as ResizeObserver);
    });

    expect(el).toHaveAttribute("data-font-px", "32");
    expect(el).toHaveStyle({ fontSize: "32px" });
  });
});
