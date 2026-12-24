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

    rerender(<CardContent card={CARD} revealed={true} />);
    expect(screen.queryByTestId("tap-hint")).not.toBeInTheDocument();
  });

  it("does not render the CEFR badge itself — AnimatedCard pins it outside the flip rotator", () => {
    // Placing the badge outside the rotator avoids duplicating it on both faces.
    render(<CardContent card={{ ...CARD, cefrLevel: "B1" }} revealed={true} />);

    expect(screen.queryByLabelText(/CEFR level/)).toBeNull();
    expect(screen.getByText("Hello")).toBeInTheDocument();
    expect(screen.getByText("Hola")).toBeInTheDocument();
  });

  it("keeps the front size constant across an in-place reveal (reveal must not resize the headword)", () => {
    const { rerender } = render(
      <CardContent card={{ ...CARD, front: "Hello" }} revealed={false} />,
    );
    expect(screen.getByText("Hello")).toHaveStyle({ fontSize: "48px" });

    rerender(<CardContent card={{ ...CARD, front: "Hello" }} revealed={true} />);
    expect(screen.getByText("Hello")).toHaveStyle({ fontSize: "48px" });
  });
});

describe("<SwipeCard>", () => {
  it("is wrapped in React.memo so the stacked cards bail out of re-render during a drag", () => {
    // The dynamic import renders null here, so a render spy cannot observe AnimatedCard.
    expect((SwipeCard as unknown as { $$typeof: symbol }).$$typeof).toBe(Symbol.for("react.memo"));
  });
});
