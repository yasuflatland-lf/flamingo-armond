// @vitest-environment happy-dom
import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { CardContent, SwipeCard, type SwipeCardData } from "./swipe-card";

const CARD: SwipeCardData = {
  id: "card-1",
  front: "Hello",
  back: "Hola",
  cefrLevel: null,
  cardgroupId: "cg-1",
};

describe("<CardContent>", () => {
  it("renders the card front and back", () => {
    render(<CardContent card={CARD} revealed={true} />);

    expect(screen.getByText("Hello")).toBeInTheDocument();
    expect(screen.getByText("Hola")).toBeInTheDocument();
  });

  it("hides the back until the card is revealed", () => {
    render(<CardContent card={CARD} revealed={false} />);

    expect(screen.getByText("Hello")).toBeInTheDocument();
    expect(screen.queryByText("Hola")).not.toBeInTheDocument();
  });

  it("shows the tap-affordance hint only while the card is un-revealed", () => {
    const { rerender } = render(<CardContent card={CARD} revealed={false} />);

    const hint = screen.getByTestId("tap-hint");
    expect(hint).toBeInTheDocument();
    expect(hint).toHaveAttribute("aria-hidden", "true");
    expect(hint).toHaveClass("motion-safe:animate-tap-pulse");
    expect(hint).toHaveClass("motion-reduce:opacity-40");

    rerender(<CardContent card={CARD} revealed={true} />);
    expect(screen.queryByTestId("tap-hint")).not.toBeInTheDocument();
  });

  it("does not render rating buttons inside the card", () => {
    render(<CardContent card={CARD} revealed={true} />);

    expect(screen.queryByRole("button", { name: "Again" })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Hard" })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Easy" })).not.toBeInTheDocument();
  });

  it("does not render the CEFR badge itself — AnimatedCard pins it outside the flip rotator", () => {
    // Placing the badge outside the rotator avoids duplicating it on both faces.
    render(<CardContent card={{ ...CARD, cefrLevel: "B1" }} revealed={true} />);

    expect(screen.queryByLabelText(/CEFR level/)).toBeNull();
    expect(screen.getByText("Hello")).toBeInTheDocument();
    expect(screen.getByText("Hola")).toBeInTheDocument();
  });

  it("wraps the front term at word boundaries, never mid-word (break-normal, not break-words/nowrap)", () => {
    render(<CardContent card={{ ...CARD, front: "cardiovascular" }} revealed={false} />);

    const frontEl = screen.getByText("cardiovascular");
    expect(frontEl).toHaveClass("break-normal");
    expect(frontEl).not.toHaveClass("break-words");
    expect(frontEl).not.toHaveClass("break-all");
    expect(frontEl).not.toHaveClass("whitespace-nowrap");
  });

  it("wraps the back translation at word boundaries too, never mid-word", () => {
    render(<CardContent card={{ ...CARD, back: "electroencephalographically" }} revealed={true} />);

    const backEl = screen.getByText("electroencephalographically");
    expect(backEl).toHaveClass("break-normal");
    expect(backEl).not.toHaveClass("break-words");
    expect(backEl).not.toHaveClass("break-all");
  });

  it("applies the fixed front-fit ceiling (maxPx=48) as an inline font size when unrevealed", () => {
    // Without layout measurements, useFitText leaves the font at its ceiling.
    render(<CardContent card={{ ...CARD, front: "Hello" }} revealed={false} />);

    expect(screen.getByText("Hello")).toHaveStyle({ fontSize: "48px" });
  });

  it("keeps the same front-fit ceiling (48px) when revealed — the headword does not shrink on flip", () => {
    render(<CardContent card={{ ...CARD, front: "Hello" }} revealed={true} />);

    expect(screen.getByText("Hello")).toHaveStyle({ fontSize: "48px" });
  });

  it("keeps the front size constant across an in-place reveal (reveal must not resize the headword)", () => {
    const { rerender } = render(
      <CardContent card={{ ...CARD, front: "Hello" }} revealed={false} />,
    );
    expect(screen.getByText("Hello")).toHaveStyle({ fontSize: "48px" });

    rerender(<CardContent card={{ ...CARD, front: "Hello" }} revealed={true} />);
    expect(screen.getByText("Hello")).toHaveStyle({ fontSize: "48px" });
  });

  it("reserves horizontal padding so a long front term cannot slide under the badge", () => {
    // The test environment cannot measure overlap directly.
    const longFront = "Pneumonoultramicroscopicsilicovolcanoconiosis";
    render(<CardContent card={{ ...CARD, front: longFront, cefrLevel: "C1" }} revealed={true} />);

    const frontEl = screen.getByText(longFront);
    expect(frontEl).toBeInTheDocument();

    const contentBlock = frontEl.parentElement;
    expect(contentBlock).not.toBeNull();
    expect(contentBlock).toHaveClass("px-10");

    const outerCard = contentBlock?.parentElement;
    expect(outerCard).not.toBeNull();
    expect(outerCard).toHaveClass("relative");
  });
});

describe("<SwipeCard>", () => {
  it("is wrapped in React.memo so the stacked cards bail out of re-render during a drag", () => {
    // The dynamic import renders null here, so a render spy cannot observe AnimatedCard.
    expect((SwipeCard as unknown as { $$typeof: symbol }).$$typeof).toBe(Symbol.for("react.memo"));
  });
});
