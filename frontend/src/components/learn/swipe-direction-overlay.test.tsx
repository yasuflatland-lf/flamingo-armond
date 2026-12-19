// @vitest-environment happy-dom
import { screen } from "@testing-library/react";
import fc from "fast-check";
import { describe, expect, it } from "vitest";
import { renderWithIntl } from "@/test/render-with-intl";
import jaMessages from "../../../messages/ja.json";
import { SwipeDirectionOverlay } from "./swipe-direction-overlay";

describe("SwipeDirectionOverlay — localized labels (ja locale)", () => {
  // Read the expected copy from the ja catalog rather than inlining the CJK
  // literals; this proves the label flows through next-intl `t(...)` and would
  // fail if the component reverted to hardcoded English labels.
  it.each([
    ["left", jaMessages.Learn.again],
    ["down", jaMessages.Learn.hard],
    ["right", jaMessages.Learn.easy],
  ] as const)("renders the ja label for direction %s", (direction, label) => {
    renderWithIntl(<SwipeDirectionOverlay direction={direction} intensity={1} />, {
      locale: "ja",
      messages: jaMessages,
    });
    expect(screen.getByText(label)).toBeInTheDocument();
    // The English literal must NOT appear under the ja locale.
    expect(screen.queryByText("Again")).not.toBeInTheDocument();
    expect(screen.queryByText("Hard")).not.toBeInTheDocument();
    expect(screen.queryByText("Easy")).not.toBeInTheDocument();
  });
});

describe("SwipeDirectionOverlay — opacity", () => {
  it("fades linearly from 0.25 to 1 and clamps the intensity to [0, 1] (property)", () => {
    const { container, rerender } = renderWithIntl(
      <SwipeDirectionOverlay direction="right" intensity={0} />,
    );
    fc.assert(
      fc.property(fc.double({ min: -5, max: 5, noNaN: true }), (intensity) => {
        rerender(<SwipeDirectionOverlay direction="right" intensity={intensity} />);
        const expected = intensity <= 0 ? 0.25 : intensity >= 1 ? 1 : 0.25 + intensity * 0.75;
        const label = container.querySelector<HTMLElement>(":scope > div > div");
        expect(Number(label?.style.opacity)).toBeCloseTo(expected, 10);
      }),
      { examples: [[0], [0.5], [1]] },
    );
  });
});

describe("SwipeDirectionOverlay — null direction", () => {
  it("returns null (empty DOM) when direction is null", () => {
    const { container } = renderWithIntl(<SwipeDirectionOverlay direction={null} intensity={1} />);
    expect(container).toBeEmptyDOMElement();
  });
});
