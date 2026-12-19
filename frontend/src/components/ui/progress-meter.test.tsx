// @vitest-environment happy-dom

import { render, screen } from "@testing-library/react";
import fc from "fast-check";
import { describe, expect, it } from "vitest";
import { ProgressMeter } from "./progress-meter";

describe("ProgressMeter", () => {
  it("renders a progressbar whose accessible name equals the label", () => {
    render(<ProgressMeter value={10} max={20} label="Acquisition progress" />);
    const bar = screen.getByRole("progressbar", { name: "Acquisition progress" });
    expect(bar).toBeTruthy();
  });

  it("computes aria-valuenow and fill width from value / max", () => {
    render(<ProgressMeter value={120} max={500} label="progress" />);
    const bar = screen.getByRole("progressbar");
    expect(bar.getAttribute("aria-valuenow")).toBe("24");
    const fill = bar.firstElementChild as HTMLElement;
    expect(fill.style.width).toBe("24%");
  });

  it("always exposes a whole percentage in [0, 100] and a fill width that matches it (property)", () => {
    const input = fc.oneof(fc.integer({ min: -10, max: 2000 }), fc.constantFrom(NaN, Infinity));
    const { rerender } = render(<ProgressMeter value={0} max={1} label="progress" />);
    fc.assert(
      fc.property(input, input, (value, max) => {
        rerender(<ProgressMeter value={value} max={max} label="progress" />);
        const bar = screen.getByRole("progressbar");
        const now = Number(bar.getAttribute("aria-valuenow") ?? NaN);
        expect(Number.isInteger(now)).toBe(true);
        expect(now).toBeGreaterThanOrEqual(0);
        expect(now).toBeLessThanOrEqual(100);
        const fill = bar.firstElementChild as HTMLElement;
        expect(fill.style.width).toMatch(/%$/);
        expect(Math.abs(Number.parseFloat(fill.style.width) - now)).toBeLessThanOrEqual(0.5);
        if (!Number.isFinite(value) || !Number.isFinite(max) || value <= 0 || max <= 0) {
          expect(now).toBe(0);
        } else if (value >= max) {
          expect(now).toBe(100);
        }
      }),
      {
        examples: [
          [-5, 100],
          [5, 0],
          [210, 210],
        ],
      },
    );
  });

  it("forwards className onto the track element", () => {
    render(<ProgressMeter value={1} max={2} label="progress" className="h-3" />);
    expect(screen.getByRole("progressbar").className).toContain("h-3");
  });

  it("rounds aria-valuenow but keeps the fill width at full precision", () => {
    render(<ProgressMeter value={1} max={3} label="progress" />);
    const bar = screen.getByRole("progressbar");
    expect(bar.getAttribute("aria-valuenow")).toBe("33");
    const fill = bar.firstElementChild as HTMLElement;
    expect(fill.style.width.startsWith("33.3")).toBe(true);
  });

  it("exposes a static [0, 100] range", () => {
    render(<ProgressMeter value={1} max={2} label="progress" />);
    const bar = screen.getByRole("progressbar");
    expect(bar.getAttribute("aria-valuemin")).toBe("0");
    expect(bar.getAttribute("aria-valuemax")).toBe("100");
  });
});
