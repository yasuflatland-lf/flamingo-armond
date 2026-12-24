// @vitest-environment happy-dom
import { screen, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import type { MyLearningStatsQuery } from "@/generated/graphql";
import { renderWithIntl } from "@/test/render-with-intl";
import jaMessages from "../../../messages/ja.json";
import { StatsClient } from "./stats-client";

type Stats = MyLearningStatsQuery["myLearningStats"];

// Distinct values prevent getByText collisions.
const populatedStats: Stats = {
  __typename: "LearningStats",
  ownsAnyDeck: true,
  mastery: {
    __typename: "MasteryBreakdown",
    inProgress: 420,
    learned: 520,
    mature: 300,
    totalStudied: 1240,
  },
  decks: [
    {
      __typename: "DeckMastery",
      cardgroup: { __typename: "Cardgroup", id: "cg-1", name: "Spanish Vocab" },
      totalCards: 500,
      learnedCards: 100,
      matureCards: 20,
    },
  ],
  studyStreak: { __typename: "StudyStreak", days: 9, throughPreviousDay: false },
  performanceWindows: {
    __typename: "PerformanceWindows",
    days365: {
      __typename: "PerformanceMetrics",
      retentionRate: 0.78,
      successRate: 0.84,
      reviewCount: 1430,
      knownReviewCount: 1200,
      avgDifficulty: 0.62,
    },
    days30: {
      __typename: "PerformanceMetrics",
      retentionRate: 0.75,
      successRate: 0.8,
      reviewCount: 300,
      knownReviewCount: 250,
      avgDifficulty: 0.6,
    },
    days7: {
      __typename: "PerformanceMetrics",
      retentionRate: 0.7,
      successRate: 0.76,
      reviewCount: 70,
      knownReviewCount: 60,
      avgDifficulty: 0.58,
    },
  },
  strugglingCards: [
    {
      __typename: "StrugglingCard",
      card: {
        __typename: "Card",
        id: "card-1",
        front: "Ephemeral",
        cardgroup: { __typename: "Cardgroup", id: "cg-2", name: "Japanese Kanji" },
      },
      lapses: 7,
    },
  ],
};

const noReviewWindows: Stats["performanceWindows"] = {
  ...populatedStats.performanceWindows,
  days365: { ...populatedStats.performanceWindows.days365, reviewCount: 0, knownReviewCount: 0 },
  days30: { ...populatedStats.performanceWindows.days30, reviewCount: 0, knownReviewCount: 0 },
  days7: { ...populatedStats.performanceWindows.days7, reviewCount: 0, knownReviewCount: 0 },
};

const zeroMastery: Stats["mastery"] = {
  __typename: "MasteryBreakdown",
  inProgress: 0,
  learned: 0,
  mature: 0,
  totalStudied: 0,
};

const zeroDeck: Stats["decks"][number] = {
  __typename: "DeckMastery",
  cardgroup: { __typename: "Cardgroup", id: "cg-1", name: "Spanish Vocab" },
  totalCards: 500,
  learnedCards: 0,
  matureCards: 0,
};

function renderStats(stats: Stats, intl?: { locale: "en" | "ja"; messages: typeof jaMessages }) {
  return renderWithIntl(<StatsClient stats={stats} />, intl);
}

// With only the struggling list, the second column would leave an empty gutter.
const TWO_TRACK_CLASS = "lg:grid-cols-[4fr_3fr]";

function contentGrid() {
  const grid = screen.getByText("Struggling cards").closest("section")?.parentElement;
  if (!grid) throw new Error("content grid not found");
  return grid;
}

describe("<StatsClient>", () => {
  describe("populated (studied > 0)", () => {
    it("renders the acquired headline and the three funnel legend counts", () => {
      renderStats(populatedStats);

      expect(screen.getByText("820")).toBeInTheDocument();
      expect(screen.getByText("420")).toBeInTheDocument();
      expect(screen.getByText("520")).toBeInTheDocument();
      expect(screen.getByText("300")).toBeInTheDocument();
    });

    it("renders all five diagnostic tiles, each value paired under its own label", () => {
      renderStats(populatedStats);

      // Checking values alone would miss swapped metrics.
      const tile = (label: string) => {
        const card = screen.getByText(label).closest("div")?.parentElement;
        if (!card) throw new Error(`StatTile card not found for "${label}"`);
        return within(card);
      };

      expect(tile("Retention").getByText("78%")).toBeInTheDocument();
      expect(tile("Success").getByText("84%")).toBeInTheDocument();
      expect(screen.queryByText("Lapse")).not.toBeInTheDocument();
      expect(tile("Streak").getByText("9 days")).toBeInTheDocument();
      expect(tile("Reviews").getByText("1,430")).toBeInTheDocument();
      expect(tile("Avg difficulty").getByText("6.2")).toBeInTheDocument();
    });

    it("wires a help-hint trigger onto each of the five diagnostic tiles", () => {
      renderStats(populatedStats);
      for (const metric of ["Retention", "Success", "Streak", "Reviews", "Avg difficulty"]) {
        expect(screen.getByRole("button", { name: `About ${metric}` })).toBeInTheDocument();
      }
    });

    it("renders per-deck rows with the acquired/total count and a filled progressbar", () => {
      renderStats(populatedStats);

      expect(screen.getByText("Spanish Vocab")).toBeInTheDocument();
      expect(screen.getByText("120/500")).toBeInTheDocument();
      expect(screen.getByText("24%")).toBeInTheDocument();

      const meter = screen.getByRole("progressbar", { name: "Spanish Vocab" });
      expect(meter).toHaveAttribute("aria-valuenow", "24");
    });

    it("renders struggling rows with front, deck name, and lapse count", () => {
      renderStats(populatedStats);

      expect(screen.getByText("Ephemeral")).toBeInTheDocument();
      expect(screen.getByText("Japanese Kanji")).toBeInTheDocument();
      expect(screen.getByText("7 lapses")).toBeInTheDocument();
    });

    it("lays the per-deck and struggling sections out on the two-track grid", () => {
      renderStats(populatedStats);

      expect(contentGrid()).toHaveClass(TWO_TRACK_CLASS);
    });
  });

  describe("ICU plural singular forms", () => {
    it("renders '1 day' for a single-day streak", () => {
      renderStats({
        ...populatedStats,
        studyStreak: { ...populatedStats.studyStreak, days: 1 },
      });
      expect(screen.getByText("1 day")).toBeInTheDocument();
    });

    it("renders '1 lapse' for a single-lapse card", () => {
      renderStats({
        ...populatedStats,
        strugglingCards: [
          {
            __typename: "StrugglingCard",
            card: {
              __typename: "Card",
              id: "card-1",
              front: "Ephemeral",
              cardgroup: { __typename: "Cardgroup", id: "cg-2", name: "Japanese Kanji" },
            },
            lapses: 1,
          },
        ],
      });
      expect(screen.getByText("1 lapse")).toBeInTheDocument();
    });
  });

  describe("dormant learner (reviewCount === 0)", () => {
    it("replaces the diagnostic tiles with an empty state (no fabricated rates)", () => {
      renderStats({
        ...populatedStats,
        performanceWindows: {
          ...populatedStats.performanceWindows,
          // Known reviews are a subset of all reviews.
          days365: {
            ...populatedStats.performanceWindows.days365,
            reviewCount: 0,
            knownReviewCount: 0,
          },
        },
      });

      expect(screen.getByText("No reviews in the last 365 days.")).toBeInTheDocument();
      expect(screen.queryByText("78%")).not.toBeInTheDocument();
      expect(screen.getByText("Diagnostics")).toBeInTheDocument();
    });
  });

  describe("truly-new user (studied === 0 && decks === [] && !ownsAnyDeck)", () => {
    const welcomeStats: Stats = {
      ...populatedStats,
      ownsAnyDeck: false,
      mastery: zeroMastery,
      performanceWindows: noReviewWindows,
      decks: [],
      strugglingCards: [],
    };

    it("renders only the welcome empty state with both CTAs", () => {
      renderStats(welcomeStats);

      expect(screen.getByText("Your progress starts here")).toBeInTheDocument();
      expect(screen.getByRole("link", { name: "Browse the catalog" })).toHaveAttribute(
        "href",
        "/catalog",
      );
      expect(screen.getByRole("link", { name: "Create a deck" })).toHaveAttribute(
        "href",
        "/cardgroups/new",
      );
      expect(screen.queryByText("Your deck has no cards yet")).not.toBeInTheDocument();
    });

    it("collapses every content section (mastery / diagnostics / per-deck / struggling absent)", () => {
      renderStats(welcomeStats);

      expect(screen.queryByText("Words acquired")).not.toBeInTheDocument();
      expect(screen.queryByText("Retention")).not.toBeInTheDocument();
      expect(screen.queryByText("Per-deck acquisition")).not.toBeInTheDocument();
      expect(screen.queryByText("Struggling cards")).not.toBeInTheDocument();
    });
  });

  describe("empty-deck user (studied === 0 && decks === [] && ownsAnyDeck)", () => {
    // The backend omits decks with no cards.
    const emptyDeckStats: Stats = {
      ...populatedStats,
      ownsAnyDeck: true,
      mastery: zeroMastery,
      performanceWindows: noReviewWindows,
      decks: [],
      strugglingCards: [],
    };

    it("renders the empty-deck state (add cards CTA), not the welcome state", () => {
      renderStats(emptyDeckStats);

      expect(screen.getByText("Your deck has no cards yet")).toBeInTheDocument();
      expect(screen.getByRole("link", { name: "Add cards" })).toHaveAttribute(
        "href",
        "/cardgroups",
      );
      expect(screen.queryByText("Your progress starts here")).not.toBeInTheDocument();
      expect(screen.queryByRole("link", { name: "Browse the catalog" })).not.toBeInTheDocument();
    });

    it("collapses every content section (mastery / diagnostics / per-deck / struggling absent)", () => {
      renderStats(emptyDeckStats);

      expect(screen.queryByText("Words acquired")).not.toBeInTheDocument();
      expect(screen.queryByText("Retention")).not.toBeInTheDocument();
      expect(screen.queryByText("Per-deck acquisition")).not.toBeInTheDocument();
      expect(screen.queryByText("Struggling cards")).not.toBeInTheDocument();
    });
  });

  describe("has decks but nothing studied (studied === 0 && decks non-empty)", () => {
    const notStudiedStats: Stats = {
      ...populatedStats,
      mastery: zeroMastery,
      decks: [zeroDeck],
      performanceWindows: noReviewWindows,
      strugglingCards: [],
    };

    it("renders the not-studied empty state with the start-studying CTA", () => {
      renderStats(notStudiedStats);

      expect(screen.getByText("No progress to show yet")).toBeInTheDocument();
      expect(screen.getByRole("link", { name: "Start studying" })).toHaveAttribute(
        "href",
        "/cardgroups",
      );
    });

    it("still renders per-deck rows at 0% and the struggling empty state", () => {
      renderStats(notStudiedStats);

      expect(screen.getByText("Spanish Vocab")).toBeInTheDocument();
      expect(screen.getByText("0/500")).toBeInTheDocument();
      expect(screen.getByRole("progressbar", { name: "Spanish Vocab" })).toHaveAttribute(
        "aria-valuenow",
        "0",
      );
      expect(screen.getByText("Nothing tricky right now")).toBeInTheDocument();
    });
  });

  describe("review history without studied cards (studied === 0 && reviewCount > 0)", () => {
    const historyStats: Stats = {
      ...populatedStats,
      mastery: zeroMastery,
      decks: [],
      strugglingCards: [],
    };

    it("shows the diagnostics below the welcome state after every deck was deleted", () => {
      renderStats({ ...historyStats, ownsAnyDeck: false });

      expect(screen.getByText("Your progress starts here")).toBeInTheDocument();
      expect(screen.getByText("Streak")).toBeInTheDocument();
      const reviews = screen.getByText("Reviews").closest("div")?.parentElement;
      if (!reviews) throw new Error("Reviews tile not found");
      expect(within(reviews).getByText("1,430")).toBeInTheDocument();
      expect(screen.queryByText("Words acquired")).not.toBeInTheDocument();
    });

    it("shows the diagnostics below the empty-deck state", () => {
      renderStats(historyStats);

      expect(screen.getByText("Your deck has no cards yet")).toBeInTheDocument();
      expect(screen.getByText("Streak")).toBeInTheDocument();
    });

    it("shows the diagnostics between the not-studied state and the per-deck list", () => {
      renderStats({ ...historyStats, decks: [zeroDeck] });

      const empty = screen.getByRole("heading", { name: "No progress to show yet" });
      const diagnostics = screen.getByRole("heading", { name: "Diagnostics" });
      const perDeck = screen.getByRole("heading", { name: "Per-deck acquisition" });
      expect(screen.getByText("Streak")).toBeInTheDocument();
      expect(screen.getByText("Spanish Vocab")).toBeInTheDocument();
      expect(
        empty.compareDocumentPosition(diagnostics) & Node.DOCUMENT_POSITION_FOLLOWING,
      ).toBeTruthy();
      expect(
        diagnostics.compareDocumentPosition(perDeck) & Node.DOCUMENT_POSITION_FOLLOWING,
      ).toBeTruthy();
    });
  });

  describe("populated but no decks (studied > 0 && decks === [])", () => {
    // A deck can be deleted between the mastery and per-deck reads.
    const noDecksStats: Stats = { ...populatedStats, decks: [] };

    it("omits the per-deck section instead of rendering it headed-but-empty", () => {
      renderStats(noDecksStats);

      expect(screen.queryByText("Per-deck acquisition")).not.toBeInTheDocument();
      expect(screen.queryByText("Spanish Vocab")).not.toBeInTheDocument();
    });

    it("still renders mastery, diagnostics, and the struggling list", () => {
      renderStats(noDecksStats);

      expect(screen.getByText("820")).toBeInTheDocument();
      expect(screen.getByText("Diagnostics")).toBeInTheDocument();
      expect(screen.getByText("Struggling cards")).toBeInTheDocument();
      expect(screen.getByText("Ephemeral")).toBeInTheDocument();
    });

    it("drops the two-track grid so the struggling list spans the full width", () => {
      renderStats(noDecksStats);

      expect(contentGrid()).not.toHaveClass(TWO_TRACK_CLASS);
    });
  });

  describe("populated but no struggling cards (strugglingCards === [])", () => {
    const noStrugglingStats: Stats = { ...populatedStats, strugglingCards: [] };

    it("shows the struggling empty state while the rest of the page renders normally", () => {
      renderStats(noStrugglingStats);

      expect(screen.getByText("Nothing tricky right now")).toBeInTheDocument();
      expect(screen.queryByText("Ephemeral")).not.toBeInTheDocument();

      expect(screen.getByText("820")).toBeInTheDocument();
      expect(screen.getByText("Per-deck acquisition")).toBeInTheDocument();
      expect(screen.getByText("Spanish Vocab")).toBeInTheDocument();
    });
  });

  describe("localization", () => {
    it("renders the English copy under the default (en) locale", () => {
      renderStats(populatedStats);

      expect(screen.getByRole("heading", { name: "Progress" })).toBeInTheDocument();
      expect(screen.getByText("Struggling cards")).toBeInTheDocument();
    });

    it("renders the Japanese catalog under the ja locale", () => {
      renderStats(
        {
          ...populatedStats,
          studyStreak: { ...populatedStats.studyStreak, days: 100, throughPreviousDay: true },
        },
        { locale: "ja", messages: jaMessages },
      );
      expect(
        screen.getByText(jaMessages.Stats.diagnosticsStreakCaptionThroughYesterday),
      ).toBeInTheDocument();

      // The language policy restricts CJK literals.
      expect(screen.queryByText("Progress")).not.toBeInTheDocument();
      expect(screen.queryByText("Struggling cards")).not.toBeInTheDocument();
      expect(screen.getByText("820")).toBeInTheDocument();
      expect(screen.getByText("Ephemeral")).toBeInTheDocument();
    });
  });
});
