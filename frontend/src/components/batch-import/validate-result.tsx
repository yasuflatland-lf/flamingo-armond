"use client";

import { ChevronDown } from "lucide-react";
import { useTranslations } from "next-intl";
import type { JSX } from "react";
import { memo, useState } from "react";
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from "@/components/ui/collapsible";
import type {
  CardImportErrorKind,
  ValidateCardImportQuery as ValidateCardImportQueryData,
} from "@/generated/graphql";
import { cn } from "@/lib/utils";

export type ValidationResult = ValidateCardImportQueryData["validateCardImport"];

/**
 * `DUPLICATE` is non-fatal: the row still persisted via last-write-wins, so it
 * reads as a warning. Every other kind dropped a row and reads as an error.
 */
export function isWarningKind(kind: CardImportErrorKind | undefined): boolean {
  return kind === "DUPLICATE";
}

/**
 * Maximum number of preview / error rows rendered at once. The backend accepts
 * up to 5000 import rows, so an uncapped preview mounts thousands of DOM nodes
 * and re-reconciles them on every textarea keystroke. Rows beyond the cap are
 * summarised by an "…and N more" line — the full result still imports; only the
 * on-screen preview is truncated.
 */
const PREVIEW_ROW_CAP = 200;

/**
 * Renders a list of line-level import/validation messages. A `DUPLICATE`-kind
 * row reads as a non-fatal warning (amber — the row still persisted via
 * last-write-wins); every other kind, and any row without a kind (validation
 * step), reads as a blocking error (red).
 *
 * The list is capped at `PREVIEW_ROW_CAP` rows and memoized so a referentially
 * stable `errors` prop bails out of the wizard's per-keystroke re-renders.
 */
export const ErrorList = memo(function ErrorList(props: {
  errors: Array<{ line: number; message: string; kind?: CardImportErrorKind }>;
  className?: string;
  role?: string;
}): JSX.Element {
  const { errors, className, role } = props;
  const t = useTranslations("BatchImport");
  const shown = errors.slice(0, PREVIEW_ROW_CAP);
  const remaining = errors.length - shown.length;
  return (
    <ul className={cn("space-y-1", className)} role={role}>
      {shown.map((err) => (
        <li
          key={`${err.line}-${err.message}`}
          className={cn(
            "rounded-md px-3 py-2 text-sm",
            isWarningKind(err.kind)
              ? "bg-warning/15 text-warning-foreground"
              : "bg-destructive/10 text-destructive",
          )}
        >
          <span className="font-medium">{t("errorLine", { line: err.line })}</span> {err.message}
        </li>
      ))}
      {remaining > 0 && (
        <li className="px-3 py-2 text-sm text-muted-foreground">
          {t("andMoreRows", { count: remaining })}
        </li>
      )}
    </ul>
  );
});

/**
 * Unified collapsible for the validate result: a preview table when valid, an
 * error list when invalid. Collapsed when valid, open when invalid.
 *
 * The preview table is capped at `PREVIEW_ROW_CAP` rows and the component is
 * memoized so a referentially stable `result` prop bails out of the wizard's
 * per-keystroke re-renders.
 */
export const ValidateResult = memo(function ValidateResult(props: {
  result: ValidationResult;
}): JSX.Element {
  const { result } = props;
  const t = useTranslations("BatchImport");
  const [open, setOpen] = useState<boolean>(!result.valid);
  const previewCards = result.parsedCards.slice(0, PREVIEW_ROW_CAP);
  const remainingRows = result.parsedCards.length - previewCards.length;

  let triggerLabel: string;
  if (result.valid) {
    triggerLabel = t("showPreview", { count: result.parsedCards.length });
  } else if (open) {
    triggerLabel = t("hideErrors");
  } else {
    triggerLabel = t("showErrors", { count: result.errors.length });
  }

  return (
    <Collapsible open={open} onOpenChange={setOpen} className="rounded-md border border-border">
      <CollapsibleTrigger
        className="flex w-full items-center justify-between px-3 py-2 text-sm font-medium hover:bg-muted/50 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2"
        data-testid="batch-import-preview-toggle"
      >
        <span>{triggerLabel}</span>
        <ChevronDown
          aria-hidden="true"
          className={cn("size-4 transition-transform", open && "rotate-180")}
        />
      </CollapsibleTrigger>
      <CollapsibleContent>
        {result.valid ? (
          <div className="overflow-auto border-t border-border">
            <table className="w-full text-sm">
              <thead className="bg-muted/50">
                <tr>
                  <th className="px-3 py-2 text-left font-medium text-muted-foreground">
                    {t("previewLine")}
                  </th>
                  <th className="px-3 py-2 text-left font-medium text-muted-foreground">
                    {t("previewFront")}
                  </th>
                  <th className="px-3 py-2 text-left font-medium text-muted-foreground">
                    {t("previewBack")}
                  </th>
                </tr>
              </thead>
              <tbody>
                {previewCards.map((card) => (
                  <tr key={card.line} className="border-t border-border">
                    <td className="px-3 py-2 text-muted-foreground">{card.line}</td>
                    <td className="px-3 py-2">{card.front}</td>
                    <td className="px-3 py-2">{card.back}</td>
                  </tr>
                ))}
                {remainingRows > 0 && (
                  <tr className="border-t border-border">
                    <td colSpan={3} className="px-3 py-2 text-muted-foreground">
                      {t("andMoreRows", { count: remainingRows })}
                    </td>
                  </tr>
                )}
              </tbody>
            </table>
          </div>
        ) : (
          <ErrorList errors={result.errors} className="border-t border-border p-3" role="alert" />
        )}
      </CollapsibleContent>
    </Collapsible>
  );
});
