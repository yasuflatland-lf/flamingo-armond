"use client";

import { Trash2, X } from "lucide-react";
import { useTranslations } from "next-intl";
import { useState } from "react";
import { Button } from "@/components/ui/button";
import { ConfirmDestructiveDialog } from "@/components/ui/confirm-destructive-dialog";

export type BulkActionBarProps = {
  count: number;
  limit: number;
  busy: boolean;
  onConfirm: () => void;
  onClear: () => void;
};

export function BulkActionBar({ count, limit, busy, onConfirm, onClear }: BulkActionBarProps) {
  const [open, setOpen] = useState(false);
  const t = useTranslations("Cards");
  const tCommon = useTranslations("Common");
  const exceedsLimit = count > limit;

  return (
    <div
      className="mb-3 flex flex-col gap-2 rounded-md border border-border bg-muted/50 px-3 py-3 sm:flex-row sm:items-center sm:gap-3 sm:px-4 sm:py-2"
      data-testid="cards-bulk-action-bar"
    >
      <span className="text-center text-sm font-medium sm:flex-1 sm:text-left">
        {t("selectedCount", { count })}
      </span>
      <div className="flex flex-col gap-1 sm:items-end">
        {exceedsLimit && (
          <p className="text-sm text-muted-foreground" data-testid="cards-bulk-limit" role="status">
            {t("bulkDeleteLimit", { limit })}
          </p>
        )}
        <ConfirmDestructiveDialog
          open={open}
          onOpenChange={setOpen}
          title={t("deleteCardsTitle", { count })}
          description={tCommon("cannotBeUndone")}
          confirmLabel={t("deleteConfirmCount", { count })}
          onConfirm={() => {
            onConfirm();
            setOpen(false);
          }}
          testIds={{ confirm: "cards-bulk-confirm" }}
          trigger={
            <Button
              variant="destructiveOutline"
              size="sm"
              disabled={busy || exceedsLimit}
              data-testid="cards-bulk-delete-button"
              className="w-full sm:w-auto"
            >
              {tCommon("deleteSelected")}
              <Trash2 aria-hidden="true" className="ml-1.5 h-4 w-4" />
            </Button>
          }
        />
      </div>
      <Button variant="ghost" size="sm" className="w-full sm:w-auto" onClick={onClear}>
        {tCommon("cancel")}
        <X aria-hidden="true" className="ml-1.5 h-4 w-4" />
      </Button>
    </div>
  );
}
