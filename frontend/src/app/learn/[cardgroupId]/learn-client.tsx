"use client";

import { useTranslations } from "next-intl";
import { useState } from "react";
import { AllCaughtUp } from "@/components/learn/all-caught-up";
import { SwipeSession } from "@/components/learn/swipe-session";
import type { LearnDisplayMode } from "@/components/learn/types";
import { Button } from "@/components/ui/button";
import { ErrorBanner } from "@/components/ui/error-banner";
import { useMarkLastViewedCardgroup } from "@/features/learn/use-mark-last-viewed-cardgroup";
import { PracticeClient } from "./practice-client";
import { type LearnCard, useLearnQueue } from "./use-learn-queue";

type Props = {
  cardgroupId: string;
  initialCards: LearnCard[];
  displayMode: LearnDisplayMode;
};

export function LearnClient({ cardgroupId, initialCards, displayMode }: Props) {
  const t = useTranslations("Learn");
  const tCommon = useTranslations("Common");
  // Top-level phase switch. "practice" hands the whole screen to PracticeClient
  // (FSRS-safe re-study of today's cards). It is only entered from the
  // AllCaughtUp "Study again" action when the daily learn queue is exhausted.
  const [phase, setPhase] = useState<"learn" | "practice">("learn");

  useMarkLastViewedCardgroup(cardgroupId, "[learn]");
  const { queue, completedCount, errorMessage, retryFailedSwipe, onSwipe } = useLearnQueue({
    cardgroupId,
    initialCards,
    swipeSaveFailedMessage: t("swipeSaveFailed"),
  });

  if (phase === "practice") {
    return <PracticeClient cardgroupId={cardgroupId} />;
  }

  if (queue.length === 0) {
    return <AllCaughtUp onStudyAgain={() => setPhase("practice")} />;
  }

  return (
    <SwipeSession
      cards={queue}
      displayMode={displayMode}
      onCardSwiped={onSwipe}
      completedCount={completedCount}
      // When no banner, SwipeSession renders an `aria-hidden` spacer in the
      // leading row so the card and action bar keep their grid rows.
      topSlot={
        errorMessage ? (
          <ErrorBanner className="mx-auto flex w-full max-w-xl flex-col gap-2 sm:flex-row sm:items-center sm:justify-between">
            {errorMessage}
            {retryFailedSwipe ? (
              <Button variant="outline" size="sm" onClick={retryFailedSwipe}>
                {tCommon("retry")}
              </Button>
            ) : null}
          </ErrorBanner>
        ) : undefined
      }
    />
  );
}
