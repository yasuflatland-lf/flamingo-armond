// @vitest-environment happy-dom
import { screen } from "@testing-library/react";
import fc from "fast-check";
import { describe, expect, it } from "vitest";
import type { MyLearningStatsQuery } from "@/generated/graphql";
import { renderWithIntl } from "@/test/render-with-intl";
import { PerDeckList } from "./per-deck-list";

type Decks = MyLearningStatsQuery["myLearningStats"]["decks"];

function deck(overrides: Partial<Decks[number]> & { id: string; name: string }): Decks[number] {
  const { id, name, ...rest } = overrides;
  return {
    __typename: "DeckMastery",
    cardgroup: { __typename: "Cardgroup", id, name },
    totalCards: 0,
    learnedCards: 0,
    matureCards: 0,
    ...rest,
  };
}

describe("<PerDeckList>", () => {
  it("renders the acquired/total count, the whole-percent share, and a filled meter", () => {
    renderWithIntl(
      <PerDeckList
        decks={[
          deck({
            id: "cg-1",
            name: "Spanish Vocab",
            totalCards: 500,
            learnedCards: 100,
            matureCards: 20,
          }),
        ]}
      />,
    );

    expect(screen.getByText("Spanish Vocab")).toBeInTheDocument();
    expect(screen.getByText("120/500")).toBeInTheDocument();
    expect(screen.getByText("24%")).toBeInTheDocument();
    expect(screen.getByRole("progressbar", { name: "Spanish Vocab" })).toHaveAttribute(
      "aria-valuenow",
      "24",
    );
  });

  it("never shows more acquired cards than the deck holds and keeps the meter within 0..100 (property)", () => {
    const counts = fc.record({
      totalCards: fc.nat(999),
      learnedCards: fc.nat(999),
      matureCards: fc.nat(999),
    });

    fc.assert(
      fc.property(counts, (cards) => {
        const { totalCards, learnedCards, matureCards } = cards;
        const acquired = learnedCards + matureCards;
        const { unmount } = renderWithIntl(
          <PerDeckList decks={[deck({ id: "cg-1", name: "Spanish Vocab", ...cards })]} />,
        );

        try {
          const countPattern = /^(\d+)\/(\d+)$/;
          const count = screen.getByText(countPattern).textContent;
          const match = count?.match(countPattern);
          const displayedAcquired = Number(match?.[1]);
          const displayedTotal = Number(match?.[2]);
          expect(displayedTotal).toBe(totalCards);
          expect(displayedAcquired).toBeLessThanOrEqual(displayedTotal);
          if (acquired <= totalCards) {
            expect(displayedAcquired).toBe(acquired);
          }

          const meter = screen.getByRole("progressbar", { name: "Spanish Vocab" });
          const value = Number(meter.getAttribute("aria-valuenow") ?? NaN);
          expect(Number.isInteger(value)).toBe(true);
          expect(value).toBeGreaterThanOrEqual(0);
          expect(value).toBeLessThanOrEqual(100);
          if (totalCards === 0) {
            expect(value).toBe(0);
          }
          if (totalCards > 0 && acquired >= totalCards) {
            expect(value).toBe(100);
          }
        } finally {
          unmount();
        }
      }),
      {
        examples: [
          [{ totalCards: 2, learnedCards: 3, matureCards: 2 }],
          [{ totalCards: 0, learnedCards: 0, matureCards: 0 }],
        ],
      },
    );
  });
});
