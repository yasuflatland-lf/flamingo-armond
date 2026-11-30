"use client";

import { useTranslations } from "next-intl";
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@/components/ui/alert-dialog";
import { buttonVariants } from "@/components/ui/button";
import { ErrorBanner } from "@/components/ui/error-banner";
import type { DuplicateCardFront } from "@/lib/cards/card-mutation-outcomes";

export function DuplicateOverwriteDialog({
  duplicate,
  onConfirm,
  onCancel,
  loading,
  error,
}: {
  duplicate: DuplicateCardFront;
  onConfirm: () => void;
  onCancel: () => void;
  loading: boolean;
  error: string | null;
}) {
  const t = useTranslations("Cards");
  const tCommon = useTranslations("Common");

  return (
    <AlertDialog
      open
      onOpenChange={(open) => {
        // Radix calls onOpenChange(false) for Escape, outside-click and (by
        // default) for Action/Cancel button clicks. We suppress the Action
        // auto-close via event.preventDefault() in onConfirm so the dialog
        // can stay open if the overwrite mutation fails; everything else
        // (Escape, outside-click, the Cancel button) routes to onCancel.
        if (!open) onCancel();
      }}
    >
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>{t("duplicateTitle")}</AlertDialogTitle>
          <AlertDialogDescription>
            {t("duplicateDesc", { front: duplicate.attemptedFront })}
          </AlertDialogDescription>
        </AlertDialogHeader>

        <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
          <div className="space-y-1">
            <div className="text-xs font-medium text-muted-foreground">{t("existingBack")}</div>
            <pre className="whitespace-pre-wrap break-words rounded-md border bg-muted/40 p-2 text-sm">
              {duplicate.existingBack}
            </pre>
          </div>
          <div className="space-y-1">
            <div className="text-xs font-medium text-muted-foreground">{t("newBack")}</div>
            <pre className="whitespace-pre-wrap break-words rounded-md border bg-muted/40 p-2 text-sm">
              {duplicate.attemptedBack}
            </pre>
          </div>
        </div>

        {error ? <ErrorBanner>{error}</ErrorBanner> : null}

        <AlertDialogFooter>
          <AlertDialogCancel disabled={loading}>{tCommon("cancel")}</AlertDialogCancel>
          <AlertDialogAction
            className={buttonVariants({ variant: "destructive" })}
            onClick={(e) => {
              // Suppress Radix's default close-on-action behaviour. Closing is
              // driven by the parent clearing `duplicate` after a successful
              // overwrite; on failure the dialog must stay mounted so the user
              // can retry or cancel.
              e.preventDefault();
              onConfirm();
            }}
            disabled={loading}
          >
            {loading ? t("overwriting") : t("overwrite")}
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  );
}
