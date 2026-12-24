"use client";

import { useQuery } from "@apollo/client/react";
import { useTranslations } from "next-intl";
import { useCallback, useEffect, useRef, useState } from "react";
import { AllCaughtUp } from "@/app/learn/[cardgroupId]/_components/all-caught-up";
import { SwipeSession } from "@/app/learn/[cardgroupId]/_components/swipe-session";
import {
  hasCards,
  RATING_META,
  type SwipeDirection,
} from "@/app/learn/[cardgroupId]/_components/types";
import { AuthErrorBanner } from "@/components/ui/auth-error-banner";
import { Button } from "@/components/ui/button";
import { ErrorBanner } from "@/components/ui/error-banner";
import type { PracticeTodaysCardsQuery } from "@/generated/graphql";
import { classifyQueryError } from "@/lib/apollo/errors";
import { liftGraphQLCodes } from "@/lib/apollo/graphql-errors";
import { useBackendErrorText } from "@/lib/apollo/use-backend-error-text";
import { PracticeTodaysCardsQuery as PracticeTodaysCardsDocument } from "../queries";
import { LearnSkeleton } from "./_components/learn-skeleton";
import { advancePracticeQueue, refreshPracticeQueue } from "./practice-queue";

type PracticeCard = PracticeTodaysCardsQuery["practiceTodaysCards"][number];

export function PracticeClient({ cardgroupId }: { cardgroupId: string }) {
  const t = useTranslations("Learn");
  const { bannerOf } = useBackendErrorText();
  const tCommon = useTranslations("Common");
  const { data, loading, error, refetch } = useQuery(PracticeTodaysCardsDocument, {
    variables: { cardgroupId },
    fetchPolicy: "network-only",
    notifyOnNetworkStatusChange: true,
  });

  const [queue, setQueue] = useState<PracticeCard[]>([]);
  const needsSeedRef = useRef(true);

  const pool = data?.practiceTodaysCards;
  useEffect(() => {
    // Apollo retains the old pool during refetch, so seeding now could flash finished cards.
    if (loading || !pool) return;
    if (needsSeedRef.current) {
      needsSeedRef.current = false;
      setQueue([...pool]);
    } else {
      setQueue((current) => refreshPracticeQueue(current, pool));
    }
  }, [pool, loading]);

  // Error messages may expose user-authored card content.
  useEffect(() => {
    if (!error) return;
    console.error("[PracticeClient] query failed", {
      cardgroupId,
      codes: liftGraphQLCodes(error),
    });
  }, [error, cardgroupId]);

  const onCardSwiped = useCallback((card: PracticeCard, direction: SwipeDirection) => {
    // Practice swipes must never affect the FSRS review schedule.
    setQueue((current) => advancePracticeQueue(current, card.id, RATING_META[direction].tone));
  }, []);

  const studyAgain = useCallback(() => {
    // A new round can reuse the same pool reference.
    needsSeedRef.current = true;
    setQueue([]);
    // Apollo v4 exposes refetch failures through the hook and handles promise rejections.
    void refetch();
  }, [refetch]);

  const retry = useCallback(() => {
    needsSeedRef.current = true;
    void refetch();
  }, [refetch]);

  if (error) {
    return (
      <section className="flex flex-1 items-center justify-center">
        {classifyQueryError(error)?.kind === "unauthenticated" ? (
          <AuthErrorBanner
            testId="practice-auth-error"
            className="w-full max-w-xl"
            message={t("sessionExpired")}
            signInLabel={t("signInAgain")}
          />
        ) : (
          <ErrorBanner className="w-full max-w-xl">
            <p>{bannerOf(error, t("practiceLoadFailed"))}</p>
            <div className="mt-3">
              <Button type="button" variant="outline" onClick={retry}>
                {tCommon("retry")}
              </Button>
            </div>
          </ErrorBanner>
        )}
      </section>
    );
  }

  // Showing the completion screen during restart can invite a second click.
  if (loading && queue.length === 0) {
    return <LearnSkeleton />;
  }

  // Refetching would return the same empty pool.
  if ((pool?.length ?? 0) === 0) {
    return <AllCaughtUp heading={t("practiceEmptyHeading")} message={t("practiceEmptyMessage")} />;
  }

  if (!hasCards(queue)) {
    return (
      <AllCaughtUp
        heading={t("practiceCompleteHeading")}
        message={t("practiceCompleteMessage")}
        onStudyAgain={studyAgain}
      />
    );
  }

  return (
    <SwipeSession
      cards={queue}
      displayMode="ALWAYS_VISIBLE"
      onCardSwiped={onCardSwiped}
      topSlot={
        <div
          className="mx-auto w-full max-w-xl rounded-md border border-border bg-muted/30 p-3 text-sm text-muted-foreground"
          role="status"
        >
          {t("practiceBanner")}
        </div>
      }
    />
  );
}
