"use client";

import { useMutation } from "@apollo/client/react";
import { useTranslations } from "next-intl";
import { useId, useRef, useState } from "react";
import { ErrorBanner } from "@/components/ui/error-banner";
import { Slider } from "@/components/ui/slider";
import {
  equalsPercent,
  gridPercent,
  MAX,
  MIN,
  type Ratio,
  STEP,
  shareTenths,
  tenthsToPercent,
} from "@/features/learn/ratio";
import { mutationAuthBanner } from "@/lib/apollo/errors";
import { liftGraphQLCodes } from "@/lib/apollo/graphql-errors";
import { UpdateNewCardRatioMutation } from "./mutations";

type Props = { initialRatio: Ratio };

// Apollo v3 can fail to roll back optimistic writes on UNAUTHENTICATED errors.
export function NewCardRatioSection({ initialRatio }: Props) {
  const t = useTranslations("Profile");
  const tCommon = useTranslations("Common");
  const noticeId = useId();
  const [percent, setPercent] = useState(() => gridPercent(initialRatio));
  const [confirmedRatio, setConfirmedRatio] = useState<Ratio>(initialRatio);
  const [trackingSlider, setTrackingSlider] = useState(false);
  const [saveError, setSaveError] = useState<string | null>(null);
  const [updateRatio, { loading }] = useMutation(UpdateNewCardRatioMutation);
  // A ref lets commits read the latest confirmed value without waiting for a render.
  const confirmedRef = useRef(confirmedRatio);

  async function handleCommit(next: number) {
    if (loading) return;
    if (equalsPercent(confirmedRef.current, next)) {
      setTrackingSlider(false);
      return;
    }
    const previous = confirmedRef.current;
    setSaveError(null);
    setPercent(next);
    try {
      await updateRatio({ variables: { numerator: next, denominator: 100 } });
      const committed = { numerator: next, denominator: 100 };
      confirmedRef.current = committed;
      setConfirmedRatio(committed);
    } catch (err) {
      setPercent(gridPercent(previous));
      setSaveError(
        mutationAuthBanner(err, {
          forbidden: tCommon("forbidden"),
          unauthenticated: t("sessionExpired"),
          fallback: tCommon("somethingWentWrong"),
        }),
      );
      console.warn("[profile] updateNewCardRatio rejected", { codes: liftGraphQLCodes(err) });
    } finally {
      setTrackingSlider(false);
    }
  }

  const displayTenths = trackingSlider ? percent * 10 : shareTenths(confirmedRatio);
  const displayNewPercent = tenthsToPercent(displayTenths);
  // Rounding each side independently would display 6.3% and 93.8% for 1/16.
  const displayReviewPercent = tenthsToPercent(1000 - displayTenths);
  // Off-grid shares are at least 5/99 percentage points from the grid, beyond rounding reach.
  const noticePercent = tenthsToPercent(shareTenths(confirmedRatio));
  // A multiple of 5% can still exceed the slider cap.
  const isOffGrid = !equalsPercent(confirmedRatio, gridPercent(confirmedRatio));

  return (
    <fieldset className="flex flex-col gap-2 border-0 p-0">
      <legend className="mb-2 text-sm font-medium leading-none">{t("newCardRatio")}</legend>
      <div className="flex max-w-xs items-baseline justify-between">
        <span className="text-sm font-semibold text-brand-link">
          {t("newCardRatioNewLabel", { percent: displayNewPercent })}
        </span>
        <span className="text-sm text-muted-foreground">
          {t("newCardRatioReviewLabel", { percent: displayReviewPercent })}
        </span>
      </div>
      <Slider
        className="max-w-xs"
        min={MIN}
        max={MAX}
        step={STEP}
        value={[percent]}
        disabled={loading}
        aria-label={t("newCardRatio")}
        aria-valuetext={t("newCardRatioValueText", { newPct: percent, reviewPct: 100 - percent })}
        aria-describedby={isOffGrid ? noticeId : undefined}
        onValueChange={([next = percent]) => {
          setTrackingSlider(true);
          setPercent(next);
        }}
        onValueCommit={([next = percent]) => handleCommit(next)}
        data-testid="new-card-ratio-slider"
      />
      <div className="flex max-w-xs justify-between text-xs text-muted-foreground">
        <span>{MIN}%</span>
        <span>{MAX}%</span>
      </div>
      {isOffGrid ? (
        <p
          id={noticeId}
          className="max-w-xs text-xs text-muted-foreground"
          data-testid="new-card-ratio-custom-notice"
        >
          {t("newCardRatioCustomNotice", { percent: noticePercent })}
        </p>
      ) : null}
      {saveError ? <ErrorBanner data-testid="new-card-ratio-error">{saveError}</ErrorBanner> : null}
    </fieldset>
  );
}
