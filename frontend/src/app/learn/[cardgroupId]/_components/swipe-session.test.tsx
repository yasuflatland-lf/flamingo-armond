// @vitest-environment happy-dom
import { render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import type { SwipeCardData } from "@/app/learn/[cardgroupId]/_components/swipe-card";
import { SwipeSession } from "@/app/learn/[cardgroupId]/_components/swipe-session";
import type { NonEmptyCards } from "@/app/learn/[cardgroupId]/_components/types";

// Mock the children to avoid loading AnimatedCard or setting up an intl provider.
vi.mock("@/app/learn/[cardgroupId]/_components/swipe-card-stack", () => ({
  SwipeCardStack: ({ cards }: { cards: NonEmptyCards<SwipeCardData> }) => (
    <div data-testid="swipe-card-stack">{cards.length} cards</div>
  ),
}));

vi.mock("@/app/learn/[cardgroupId]/_components/learn-action-bar", () => ({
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

    const topSlot = screen.getByTestId("top-slot");
    const stack = screen.getByTestId("swipe-card-stack");
    expect(topSlot).toBeInTheDocument();
    expect(stack).toBeInTheDocument();
    expect(topSlot.parentElement?.firstElementChild).toBe(topSlot);
    expect(topSlot.compareDocumentPosition(stack) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
  });
});
