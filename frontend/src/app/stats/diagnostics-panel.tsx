"use client";

import { useFormatter, useTranslations } from "next-intl";
import { useState } from "react";
import { EmptyState } from "@/components/ui/empty-state";
import { StatTile } from "@/components/ui/stat-tile";
import type { MyLearningStatsQuery } from "@/generated/graphql";
import { cn } from "@/lib/utils";
import { StatHint } from "./stat-hint";

type PerformanceWindows = MyLearningStatsQuery["myLearningStats"]["performanceWindows"];
type WindowKey = "days365" | "days30" | "days7";

const WINDOW_OPTIONS: ReadonlyArray<{ key: WindowKey; days: number }> = [
  { key: "days365", days: 365 },
  { key: "days30", days: 30 },
  { key: "days7", days: 7 },
];

const PERCENT_FORMAT = { style: "percent", maximumFractionDigits: 0 } as const;

const NO_RATE_VALUE = "—";

export function DiagnosticsPanel({
  performanceWindows,
  studyStreak,
}: {
  performanceWindows: PerformanceWindows;
  studyStreak: MyLearningStatsQuery["myLearningStats"]["studyStreak"];
}) {
  const t = useTranslations("Stats");
  const format = useFormatter();
  const [selectedWindow, setSelectedWindow] = useState<WindowKey>("days365");
  const performance = performanceWindows[selectedWindow];
  const selectedDays = WINDOW_OPTIONS.find(({ key }) => key === selectedWindow)?.days ?? 365;
  // The backend reports zero retention when no known cards were reviewed.
  // A stale query or mock can omit the non-null count, making 0% misleading.
  const noKnownReviews = !(performance.knownReviewCount > 0) && performance.reviewCount > 0;

  const tiles = [
    {
      key: "retention",
      label: t("diagnosticsRetention"),
      value: noKnownReviews
        ? NO_RATE_VALUE
        : format.number(performance.retentionRate, PERCENT_FORMAT),
      caption: noKnownReviews ? t("diagnosticsNoKnownReviews") : t("diagnosticsRetentionCaption"),
      hint: t("diagnosticsRetentionHint"),
    },
    {
      key: "success",
      label: t("diagnosticsSuccess"),
      value: format.number(performance.successRate, PERCENT_FORMAT),
      caption: t("diagnosticsSuccessCaption"),
      hint: t("diagnosticsSuccessHint"),
    },
    {
      key: "streak",
      label: t("diagnosticsStreak"),
      value: t("diagnosticsStreakValue", { days: studyStreak.days }),
      caption: studyStreak.throughPreviousDay
        ? t("diagnosticsStreakCaptionThroughYesterday")
        : t("diagnosticsStreakCaption"),
      hint: t("diagnosticsStreakHint"),
    },
    {
      key: "reviews",
      label: t("diagnosticsReviews"),
      value: format.number(performance.reviewCount),
      caption: t("diagnosticsReviewsCaption"),
      hint: t("diagnosticsReviewsHint", { days: selectedDays }),
    },
    {
      key: "avgDifficulty",
      label: t("diagnosticsAvgDifficulty"),
      // The backend normalizes FSRS difficulty from 0–10 to 0–1.
      value: format.number(performance.avgDifficulty * 10, { maximumFractionDigits: 1 }),
      caption: t("diagnosticsAvgDifficultyCaption"),
      hint: t("diagnosticsAvgDifficultyHint"),
    },
  ];

  return (
    <div className="flex flex-col gap-3">
      <div className="flex items-center justify-between gap-2">
        <h2 className="text-sm font-semibold">{t("diagnosticsHeading")}</h2>
        <fieldset
          aria-label={t("diagnosticsWindowGroupAria")}
          className="inline-flex min-w-0 shrink-0 rounded-lg border-0 bg-muted p-0.5"
        >
          {WINDOW_OPTIONS.map(({ key, days }) => {
            const selected = key === selectedWindow;
            return (
              <button
                key={key}
                type="button"
                aria-label={t("diagnosticsWindowOptionAria", { days })}
                aria-pressed={selected}
                onClick={() => setSelectedWindow(key)}
                className={cn(
                  "min-h-9 min-w-11 rounded-md px-3 text-xs font-medium transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2",
                  selected
                    ? "bg-brand-primary text-brand-primary-foreground"
                    : "text-muted-foreground hover:text-foreground",
                )}
              >
                {t("diagnosticsWindowOption", { days })}
              </button>
            );
          })}
        </fieldset>
      </div>
      {performance.reviewCount === 0 ? (
        // Rates for an empty window are placeholders.
        <EmptyState
          className="p-6"
          body={t("diagnosticsNoActivityInWindow", { days: selectedDays })}
        />
      ) : (
        <div className="grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-5">
          {tiles.map((tile) => (
            <StatTile
              key={tile.key}
              label={tile.label}
              value={tile.value}
              caption={tile.caption}
              action={
                <StatHint
                  title={tile.label}
                  body={tile.hint}
                  ariaLabel={t("diagnosticsHintAriaLabel", { metric: tile.label })}
                />
              }
            />
          ))}
        </div>
      )}
    </div>
  );
}
