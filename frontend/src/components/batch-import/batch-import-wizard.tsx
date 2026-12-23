"use client";

import { useApolloClient, useLazyQuery } from "@apollo/client/react";
import type { DocumentNode } from "graphql";
import { useTranslations } from "next-intl";
import type { JSX, ReactNode } from "react";
import { useState } from "react";
import { Button } from "@/components/ui/button";
import { ErrorBanner } from "@/components/ui/error-banner";
import { Textarea } from "@/components/ui/textarea";
import type {
  CardImportTarget,
  ImportCardsMutation as ImportCardsMutationData,
} from "@/generated/graphql";
import { getBackendErrorBanner } from "@/lib/apollo/errors";
// `payload` in ValidateCardImportInput / ImportCardsInput / ImportMasterCardsInput is base64 text.
import { encodeUtf8Base64 } from "@/lib/encode-utf8-base64";
import { cn } from "@/lib/utils";
import { ValidateCardImportQuery } from "./queries";
import { resolveStep1Button } from "./step1-button";
import { ErrorList, ValidateResult, type ValidationResult } from "./validate-result";

export type ImportResult = ImportCardsMutationData["importCards"];

function resolveErrorBanner(err: unknown, fallback: string): string {
  if (!err) return "";
  return getBackendErrorBanner(err) ?? fallback;
}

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
  onImport: (payload: string) => Promise<ImportResult | null>;
  importing: boolean;
  refetchDocument: DocumentNode;
  target: CardImportTarget;
  targetId: string;
  targetName: string;
  onImported?: () => void;
  onCancel?: () => void;
}): JSX.Element {
  const {
    onImport,
    importing,
    refetchDocument,
    target,
    targetId,
    targetName,
    onImported,
    onCancel,
  } = props;
  const t = useTranslations("BatchImport");

  const [step, setStep] = useState<1 | 2>(1);
  const [payloadText, setPayloadText] = useState<string>("");
  const [validationResult, setValidationResult] = useState<ValidationResult | null>(null);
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
      const result = await runValidate({ variables: { input: { payload, target } } });
      if (result.data?.validateCardImport) {
        setValidationResult(result.data.validateCardImport);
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
      // Prevent accidental re-upsert of the same payload after a partial success.
      setValidatedPayload(null);
      try {
        await apollo.refetchQueries({ include: [refetchDocument] });
      } catch (refetchErr) {
        // The next mount/poll re-reads the list, so a refetch failure must not block closing.
        console.warn("[BatchImportWizard] cards refetch failed", {
          name: refetchErr instanceof Error ? refetchErr.name : "unknown",
          targetId,
        });
      }
      if (data.errors.length === 0) {
        onImported?.();
      }
    } catch (err) {
      setBannerError(resolveErrorBanner(err, t("unexpectedError")));
    }
  }

  const parsedCards = validationResult?.parsedCards ?? [];
  const skippedCount = validationResult?.errors.length ?? 0;
  const importWarningCount = importResult?.errors.length ?? 0;
  const importAllFailed =
    importResult != null && importResult.inserted === 0 && importResult.updated === 0;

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
                  ? skippedCount > 0
                    ? "bg-warning/15 text-warning-foreground"
                    : "bg-green-50 text-green-800"
                  : "bg-destructive/10 text-destructive",
              )}
              role="status"
              data-testid="batch-import-validate-status"
            >
              {validationResult.valid
                ? skippedCount > 0
                  ? t("validWithSkippedResult", {
                      count: parsedCards.length,
                      skipped: skippedCount,
                    })
                  : t("validResult", { count: parsedCards.length })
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
                  <ErrorBanner>
                    {t("importFailed", { count: importResult.errors.length })}
                  </ErrorBanner>
                ) : (
                  <div className="rounded-md bg-green-50 p-3 text-sm text-green-800">
                    {t("importComplete", {
                      inserted: importResult.inserted,
                      updated: importResult.updated,
                    })}
                    {importWarningCount > 0 && t("withWarnings", { count: importWarningCount })}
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
              {skippedCount > 0 && (
                <p
                  className="text-sm text-muted-foreground"
                  data-testid="batch-import-confirm-skipped"
                >
                  {t("confirmSkipped", { count: skippedCount })}
                </p>
              )}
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
