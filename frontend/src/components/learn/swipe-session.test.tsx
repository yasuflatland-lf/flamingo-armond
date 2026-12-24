// @vitest-environment happy-dom
import { render, screen } from "@testing-library/react";
import { type RefObject, useImperativeHandle, useRef } from "react";
import { describe, expect, it, vi } from "vitest";
import type { SwipeCardData } from "@/components/learn/swipe-card";
import type { SwipeCardStackHandle } from "@/components/learn/swipe-card-stack";
import { SwipeSession } from "@/components/learn/swipe-session";
import type { NonEmptyCards } from "@/components/learn/types";

// Mock the children to avoid loading AnimatedCard or setting up an intl provider.
type Direction = "left" | "down" | "right";

vi.mock("@/components/learn/swipe-card-stack", () => ({
  SwipeCardStack: (props: {
    cards: NonEmptyCards<SwipeCardData>;
    onCardSwiped: (card: SwipeCardData, direction: Direction) => void;
    ref?: RefObject<SwipeCardStackHandle | null>;
  }) => {
    const activeCardRef = useRef(props.cards[0]);
    activeCardRef.current = props.cards[0];
    useImperativeHandle(props.ref, () => ({
      triggerSwipe: (direction: Direction) => {
        props.onCardSwiped(activeCardRef.current, direction);
      },
    }));
    return <div data-testid="swipe-card-stack">{props.cards.length} cards</div>;
  },
}));

vi.mock("@/components/learn/learn-action-bar", () => ({
  LearnActionBar: () => <div data-testid="learn-action-bar" />,
}));

const CARD: SwipeCardData = {
  id: "c-1",
  front: "Hello",
  back: "Hola",
  cefrLevel: null,
  cardgroupId: "cg-1",
};

describe("<SwipeSession>", () => {
  it("renders the topSlot content in the leading grid row", () => {
    render(
      <SwipeSession
        cards={[CARD]}
        displayMode="ALWAYS_VISIBLE"
        onCardSwiped={() => {}}
        topSlot={<div data-testid="top-slot">banner</div>}
      />,
    );

    expect(screen.getByTestId("top-slot")).toBeInTheDocument();
    expect(screen.getByTestId("swipe-card-stack")).toBeInTheDocument();
  });
});
