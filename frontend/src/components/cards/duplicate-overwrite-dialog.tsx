"use client";

import { useTranslations } from "next-intl";
import { ConfirmDestructiveDialog } from "@/components/ui/confirm-destructive-dialog";
import type { DuplicateCardFront } from "@/features/cards/card-mutation-outcomes";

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

  return (
    <ConfirmDestructiveDialog
      open
      onOpenChange={(open) => {
        if (!open) onCancel();
      }}
      title={t("duplicateTitle")}
      description={t("duplicateDesc", { front: duplicate.attemptedFront })}
      confirmLabel={loading ? t("overwriting") : t("overwrite")}
      pending={loading}
      onConfirm={onConfirm}
      error={error}
    >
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
    </ConfirmDestructiveDialog>
  );
}
