"use client";

import { useApolloClient, useLazyQuery } from "@apollo/client/react";
import type { DocumentNode } from "graphql";
import { useTranslations } from "next-intl";
import type { JSX, ReactNode } from "react";
import { useState } from "react";
import { Button } from "@/components/ui/button";
import { ErrorBanner } from "@/components/ui/error-banner";
import { Textarea } from "@/components/ui/textarea";
import type { ImportCardsMutation as ImportCardsMutationData } from "@/generated/graphql";
import { getBackendErrorBanner } from "@/lib/apollo/errors";
// `payload` in ValidateCardImportInput / ImportCardsInput / ImportMasterCardsInput is base64 text.
import { encodeUtf8Base64 } from "@/lib/encode-utf8-base64";
import { cn } from "@/lib/utils";
import { ValidateCardImportQuery } from "./queries";
import { resolveStep1Button } from "./step1-button";
import { ErrorList, isWarningKind, ValidateResult, type ValidationResult } from "./validate-result";

export type ImportResult = ImportCardsMutationData["importCards"];

/**
 * Classify a raw Apollo error into a user-facing banner string, delegating to
 * the shared backend-error banner helper.
 */
function resolveErrorBanner(err: unknown, fallback: string): string {
  if (!err) return "";
  return getBackendErrorBanner(err) ?? fallback;
}

/** Quiet 2-segment progress bar showing the two import steps with a back affordance on step 2. */
function ImportStepper(props: {
  current: 1 | 2;
  importing: boolean;
  onBack: () => void;
}): JSX.Element {
  const { current, importing, onBack } = props;
  const t = useTranslations("BatchImport");
  const caption = current === 1 ? t("pasteAndReview") : t("import");
  return (
    <nav aria-label={t("importStepsAriaLabel")} className="flex items-center gap-2">
      {current === 2 ? (
        <button
          type="button"
          onClick={onBack}
          disabled={importing}
          aria-label={t("pasteAndReview")}
          className="-my-2 py-2 disabled:cursor-not-allowed disabled:opacity-50 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2"
        >
          <span className="block h-1 w-10 rounded-full bg-brand-primary" />
        </button>
      ) : (
        <div className="h-1 w-10 rounded-full bg-brand-primary" />
      )}
      <div
        className={cn("h-1 w-10 rounded-full", current === 2 ? "bg-brand-primary" : "bg-muted")}
      />
      <span className="ml-1 text-xs text-muted-foreground">{caption}</span>
      <span className="sr-only">{t("stepOf", { current })}</span>
    </nav>
  );
}

/**
 * Two-slot wizard footer: a secondary/back affordance on the left and the
 * primary/forward action on the right. The primary stays pinned to the right
 * edge even when `left` is omitted (the left cell is rendered empty), so the
 * forward action keeps a stable position across every step.
 */
function WizardFooter(props: { left?: ReactNode; right: ReactNode }): JSX.Element {
  const { left, right } = props;
  return (
    <div className="flex items-center justify-between gap-3 border-t border-border pt-4">
      <div>{left}</div>
      <div>{right}</div>
    </div>
  );
}

export function BatchImportWizard(props: {
  /**
   * Runs the feature's import mutation. Throw on transport error (surfaces as a
   * banner); return null on missing data (surfaces the unexpectedError banner).
   */
  onImport: (payload: string) => Promise<ImportResult | null>;
  /** The wrapper's `useMutation` loading flag, passed through unchanged. */
  importing: boolean;
  /** Connection document to refetch after a successful import. */
  refetchDocument: DocumentNode;
  /** Logged in the refetch-failure warn (debug context only). */
  targetId: string;
  /** Name shown in the step-2 confirm heading (deck / cardgroup name). */
  targetName: string;
  onImported?: () => void;
  onCancel?: () => void;
}): JSX.Element {
  const { onImport, importing, refetchDocument, targetId, targetName, onImported, onCancel } =
    props;
  const t = useTranslations("BatchImport");

  const [step, setStep] = useState<1 | 2>(1);
  const [payloadText, setPayloadText] = useState<string>("");
  const [validationResult, setValidationResult] = useState<ValidationResult | null>(null);
  // validatedPayload tracks the payloadText value that was in effect when the
  // last successful validate call completed. resolveStep1Button compares this
  // against the current payloadText (the isStale flag) to prevent continuing to
  // import a stale/edited payload without re-validating. It is also cleared after
  // each successful import attempt so a re-import requires re-validation.
  const [validatedPayload, setValidatedPayload] = useState<string | null>(null);
  const [importResult, setImportResult] = useState<ImportResult | null>(null);
  const [bannerError, setBannerError] = useState<string>("");

  const apollo = useApolloClient();

  const [runValidate, { loading: validating }] = useLazyQuery(ValidateCardImportQuery, {
    fetchPolicy: "no-cache",
  });

  async function handleValidate() {
    setBannerError("");
    setValidationResult(null);
    setValidatedPayload(null);
    setImportResult(null);
    try {
      const payload = encodeUtf8Base64(payloadText);
      const result = await runValidate({ variables: { input: { payload } } });
      if (result.data?.validateCardImport) {
        setValidationResult(result.data.validateCardImport);
        // Record which payloadText was validated so resolveStep1Button can detect stale edits.
        setValidatedPayload(payloadText);
      }
      if (result.error) {
        setBannerError(resolveErrorBanner(result.error, t("unexpectedError")));
      }
    } catch (err) {
      setBannerError(resolveErrorBanner(err, t("unexpectedError")));
    }
  }

  async function handleImport() {
    setBannerError("");
    setImportResult(null);
    try {
      const payload = encodeUtf8Base64(payloadText);
      const data = await onImport(payload);
      if (!data) {
        setBannerError(t("unexpectedError"));
        return;
      }
      setImportResult(data);
      // Reset the stale-guard so the user must re-validate before importing
      // again — prevents accidental re-upsert of the same payload on a
      // partial-success result where the sheet stays open.
      setValidatedPayload(null);
      // Refresh the cards list so the background list and the "N cards" badge
      // reflect the freshly imported rows.
      try {
        await apollo.refetchQueries({ include: [refetchDocument] });
      } catch (refetchErr) {
        // A failed refetch must not block closing the sheet on a successful
        // import; the next mount/poll re-reads the list. Log and continue.
        console.warn("[BatchImportWizard] cards refetch failed", {
          name: refetchErr instanceof Error ? refetchErr.name : "unknown",
          targetId,
        });
      }
      if (data.errors.length === 0) {
        // Full success: close the sheet.
        onImported?.();
      }
      // Partial failure (error rows present): keep the sheet open so the result
      // banner and error rows stay visible.
    } catch (err) {
      setBannerError(resolveErrorBanner(err, t("unexpectedError")));
    }
  }

  const parsedCards = validationResult?.parsedCards ?? [];
  // Duplicate-front rows are non-fatal warnings (last-write-wins still
  // persisted the row); every other kind is a genuine error.
  const importWarningCount = importResult?.errors.filter((e) => isWarningKind(e.kind)).length ?? 0;
  const importErrorCount = importResult?.errors.filter((e) => !isWarningKind(e.kind)).length ?? 0;
  // "Failed" is keyed on genuine errors only: warnings never block a row from
  // persisting, so a result with nothing persisted and only warnings is still
  // a success (and in practice cannot occur — a warning implies a winner row).
  const importAllFailed =
    importResult != null &&
    importResult.inserted === 0 &&
    importResult.updated === 0 &&
    importErrorCount > 0;

  function goBackToStep1() {
    setBannerError("");
    setStep(1);
  }

  const buttonSpec = resolveStep1Button({
    hasText: payloadText.trim() !== "",
    validating,
    result: validationResult,
    isStale: validatedPayload !== payloadText,
  });

  function onStep1ButtonClick() {
    if (buttonSpec.action === "validate") {
      void handleValidate();
    } else if (buttonSpec.action === "continue") {
      setImportResult(null);
      setBannerError("");
      setStep(2);
    }
  }

  return (
    <div className="space-y-6">
      <ImportStepper current={step} importing={importing} onBack={goBackToStep1} />

      {bannerError && <ErrorBanner>{bannerError}</ErrorBanner>}

      {step === 1 ? (
        <div className="space-y-4">
          <div className="space-y-2">
            <label htmlFor="batch-import-payload" className="block text-xs">
              <span className="font-medium text-muted-foreground">{t("cardsToImport")}</span>
              <span className="font-normal text-muted-foreground/70">{t("tabHint")}</span>
            </label>
            <Textarea
              id="batch-import-payload"
              data-testid="batch-import-payload"
              value={payloadText}
              onChange={(e) => setPayloadText(e.target.value)}
              rows={10}
              className="font-mono"
              placeholder={"apple\tapple (the fruit)\nbanana\ta yellow fruit"}
            />
          </div>

          {validationResult && (
            <div
              className={cn(
                "rounded-md p-3 text-sm",
                validationResult.valid
                  ? "bg-green-50 text-green-800"
                  : "bg-destructive/10 text-destructive",
              )}
              role="status"
              data-testid="batch-import-validate-status"
            >
              {validationResult.valid
                ? t("validResult", { count: parsedCards.length })
                : t("invalidResult", { count: validationResult.errors.length })}
            </div>
          )}

          {validationResult && <ValidateResult result={validationResult} />}

          <WizardFooter
            left={
              <Button type="button" variant="ghost" onClick={() => onCancel?.()}>
                {t("backToCardgroup")}
              </Button>
            }
            right={
              <Button
                type="button"
                variant={buttonSpec.action !== null ? "brand" : "outline"}
                onClick={onStep1ButtonClick}
                disabled={buttonSpec.disabled}
                data-testid="batch-import-step1-btn"
              >
                {t(buttonSpec.labelKey)}
              </Button>
            }
          />
        </div>
      ) : (
        <div className="space-y-4">
          {importResult ? (
            <section className="space-y-4">
              <div role="status">
                {importAllFailed ? (
                  <ErrorBanner>{t("importFailed", { count: importErrorCount })}</ErrorBanner>
                ) : (
                  <div className="rounded-md bg-green-50 p-3 text-sm text-green-800">
                    {t("importComplete", {
                      inserted: importResult.inserted,
                      updated: importResult.updated,
                    })}
                    {importWarningCount > 0 && t("withWarnings", { count: importWarningCount })}
                    {importErrorCount > 0 && t("withErrors", { count: importErrorCount })}
                    {"."}
                  </div>
                )}
              </div>
              {importResult.errors.length > 0 && <ErrorList errors={importResult.errors} />}
              <WizardFooter
                left={
                  <Button type="button" variant="outline" onClick={goBackToStep1}>
                    {t("backToEdit")}
                  </Button>
                }
                right={
                  <Button type="button" variant="brand" onClick={() => onImported?.()}>
                    {t("done")}
                  </Button>
                }
              />
            </section>
          ) : (
            <>
              <h2 className="text-base font-semibold">
                {t("confirmHeading", { count: parsedCards.length, cardgroupName: targetName })}
              </h2>
              <p className="text-sm text-muted-foreground">{t("confirmDesc")}</p>
              <WizardFooter
                left={
                  <Button
                    type="button"
                    variant="outline"
                    onClick={goBackToStep1}
                    disabled={importing}
                  >
                    {t("backToEdit")}
                  </Button>
                }
                right={
                  <Button
                    type="button"
                    variant="brand"
                    onClick={() => {
                      void handleImport();
                    }}
                    disabled={importing}
                    data-testid="batch-import-confirm-btn"
                  >
                    {importing ? t("importing") : t("importButton", { count: parsedCards.length })}
                  </Button>
                }
              />
            </>
          )}
        </div>
      )}
    </div>
  );
}
