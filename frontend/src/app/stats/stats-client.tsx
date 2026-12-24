"use client";

import { useTranslations } from "next-intl";
import type { ReactNode } from "react";
import { ListingPageShell } from "@/components/layout/listing-page-shell";
import type { MyLearningStatsQuery } from "@/generated/graphql";
import { cn } from "@/lib/utils";
import { DiagnosticsPanel } from "./diagnostics-panel";
import { MasterySummary } from "./mastery-summary";
import { PerDeckList } from "./per-deck-list";
import {
  EmptyDeckEmpty,
  NotStudiedEmpty,
  StrugglingEmpty,
  WelcomeEmpty,
} from "./stats-empty-states";
import { StrugglingList } from "./struggling-list";

export function StatsClient({ stats }: { stats: MyLearningStatsQuery["myLearningStats"] }) {
  const t = useTranslations("Stats");
  const studiedCount = stats.mastery.totalStudied;
  const hasDecks = stats.decks.length > 0;
  const ownsAnyDeck = stats.ownsAnyDeck;
  const hasHistory = stats.performanceWindows.days365.reviewCount > 0;
  const diagnostics = (
    <DiagnosticsPanel
      studyStreak={stats.studyStreak}
      performanceWindows={stats.performanceWindows}
    />
  );

  function withHistory(emptyState: ReactNode) {
    if (!hasHistory) return emptyState;
    return (
      <div className="flex flex-col gap-4 sm:gap-6">
        {emptyState}
        {diagnostics}
      </div>
    );
  }

  let content: ReactNode;
  if (studiedCount === 0 && !hasDecks && ownsAnyDeck === false) {
    // A stale query or mock can omit ownsAnyDeck, so only explicit false warrants a creation prompt.
    content = withHistory(<WelcomeEmpty />);
  } else if (studiedCount === 0 && !hasDecks) {
    // The backend omits decks with no cards.
    content = withHistory(<EmptyDeckEmpty />);
  } else if (studiedCount === 0) {
    // Lapses require studied cards.
    content = (
      <div className="flex flex-col gap-4 sm:gap-6">
        <NotStudiedEmpty />
        {hasHistory && diagnostics}
        <div className="grid gap-4 lg:grid-cols-[4fr_3fr]">
          <PerDeckList decks={stats.decks} />
          <StrugglingEmpty />
        </div>
      </div>
    );
  } else {
    content = (
      <div className="flex flex-col gap-4 sm:gap-6">
        <MasterySummary mastery={stats.mastery} />
        {diagnostics}
        {/* A deck can be deleted between the mastery and per-deck reads.
            A second column would leave an empty gutter beside the struggling list. */}
        <div className={cn("grid gap-4", hasDecks && "lg:grid-cols-[4fr_3fr]")}>
          {hasDecks ? <PerDeckList decks={stats.decks} /> : null}
          <StrugglingList cards={stats.strugglingCards} />
        </div>
      </div>
    );
  }

  return (
    <ListingPageShell title={t("title")} description={t("subtitle")}>
      {content}
    </ListingPageShell>
  );
}
