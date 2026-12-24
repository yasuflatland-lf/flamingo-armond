"use client";

import Link from "next/link";
import { useTranslations } from "next-intl";
import { useCallback, useState } from "react";
import { toast } from "sonner";
import { AllCaughtUp } from "@/app/learn/[cardgroupId]/_components/all-caught-up";
import { SwipeSession } from "@/app/learn/[cardgroupId]/_components/swipe-session";
import { hasCards, type LearnDisplayMode } from "@/app/learn/[cardgroupId]/_components/types";
import { AuthErrorBanner } from "@/components/ui/auth-error-banner";
import { Button } from "@/components/ui/button";
import { ErrorBanner } from "@/components/ui/error-banner";
import { useMarkLastViewedCardgroup } from "@/features/learn/use-mark-last-viewed-cardgroup";
import { LearnSkeleton } from "./_components/learn-skeleton";
import { PracticeClient } from "./practice-client";
import { type LearnCard, useLearnQueue } from "./use-learn-queue";

type Props = {
  cardgroupId: string;
  initialCards: LearnCard[];
  displayMode: LearnDisplayMode;
};

export function LearnClient({ cardgroupId, initialCards, displayMode }: Props) {
  const t = useTranslations("Learn");
  const tRetry = useTranslations("LearnSwipeRetry");
  const tCommon = useTranslations("Common");
  const [phase, setPhase] = useState<"learn" | "practice">("learn");
  const onRatingNotCounted = useCallback(() => {
    toast(t("ratingNotCounted"), { id: "learn-rating-not-counted" });
  }, [t]);

  useMarkLastViewedCardgroup(cardgroupId, "[learn]");
  const { status, completionCheckFailure, retryCompletionCheck, queue, swipeFailure, onSwipe } =
    useLearnQueue({
      cardgroupId,
      initialCards,
      onRatingNotCounted,
    });

  if (phase === "practice") {
    return <PracticeClient cardgroupId={cardgroupId} />;
  }

  if (status === "checking") return <LearnSkeleton />;

  if (status === "check-failed") {
    if (completionCheckFailure?.kind === "session-expired") {
      return (
        <AuthErrorBanner
          testId="learn-check-auth-error"
          message={t("sessionExpired")}
          signInLabel={t("signInAgain")}
        />
      );
    }
    return (
      <ErrorBanner className="mx-auto flex max-w-xl flex-col items-center gap-3">
        {completionCheckFailure?.message}
        <Button variant="outline" onClick={retryCompletionCheck}>
          {tCommon("retry")}
        </Button>
        <Link href="/cardgroups" className="underline">
          {t("backToCardgroups")}
        </Link>
      </ErrorBanner>
    );
  }

  if (!hasCards(queue)) {
    return <AllCaughtUp onStudyAgain={() => setPhase("practice")} />;
  }

  return (
    <SwipeSession
      cards={queue}
      displayMode={displayMode}
      onCardSwiped={onSwipe}
      // Keep the card and action bar in their grid rows when the banner is absent.
      topSlot={
        swipeFailure?.kind === "session-expired" ? (
          <AuthErrorBanner
            testId="learn-swipe-auth-error"
            message={t("sessionExpired")}
            signInLabel={t("signInAgain")}
          />
        ) : swipeFailure ? (
          <ErrorBanner className="mx-auto flex w-full max-w-xl flex-col gap-2 sm:flex-row sm:items-center sm:justify-between">
            {swipeFailure.kind === "retry-expired" ? tRetry("expired") : t("swipeSaveFailed")}
            {swipeFailure.kind === "save-failed" ? (
              <Button variant="outline" size="sm" onClick={swipeFailure.retry}>
                {tCommon("retry")}
              </Button>
            ) : null}
          </ErrorBanner>
        ) : undefined
      }
    />
  );
}
