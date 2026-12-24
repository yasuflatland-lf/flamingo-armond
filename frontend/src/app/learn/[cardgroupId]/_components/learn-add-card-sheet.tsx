"use client";

import { useTranslations } from "next-intl";
import { useEffect } from "react";
import { AddCardSheetContent } from "@/components/cards/add-card-sheet-content";
import { DuplicateOverwriteDialog } from "@/components/cards/duplicate-overwrite-dialog";
import { FormSheet } from "@/components/ui/form-sheet";
import { useAddCardMutations } from "@/features/cards/use-add-card-mutations";
import { useAddCardSheet } from "@/features/cards/use-add-card-sheet";
import { dispatchFlamingo, FLAMINGO_EVENT, subscribeFlamingo } from "@/lib/events/flamingo-events";

export function LearnAddCardSheet({ cardgroupId }: { cardgroupId: string }) {
  const t = useTranslations("Cards");
  // Learn has no cards connection subscription of its own.
  const { createCard, overwriteBack, creating, overwriting, createError, resetCreateCard } =
    useAddCardMutations();
  const sheet = useAddCardSheet({
    createCard: async (values) => {
      const result = await createCard(cardgroupId, values);
      if (result.status === "success") {
        dispatchFlamingo(FLAMINGO_EVENT.cardAdded, { detail: { cardgroupId } });
      }
      return result;
    },
    overwriteBack,
    resetCreateCard,
    addFailedMessage: t("addFailed"),
    overwriteFailedMessage: t("overwriteFailed"),
    mode: "close-on-success",
  });
  const { openSheet } = sheet;

  useEffect(() => {
    return subscribeFlamingo(FLAMINGO_EVENT.addCard, (detail, event) => {
      if (detail?.cardgroupId !== cardgroupId) return;
      event.preventDefault();
      openSheet();
    });
  }, [cardgroupId, openSheet]);

  return (
    <>
      <FormSheet
        title={t("addCardSheetTitle")}
        open={sheet.open}
        onOpenChange={sheet.onOpenChange}
        submitting={creating || sheet.overwriting}
        dirty={sheet.dirty}
        confirmOnDismiss
      >
        <AddCardSheetContent
          idPrefix="learn-add-card-"
          submit={sheet.handleCreate}
          submitting={creating || sheet.overwriting}
          error={createError}
          validationError={sheet.validationError}
          onDirtyChange={sheet.onDirtyChange}
        />
      </FormSheet>
      {sheet.duplicate !== null && (
        <DuplicateOverwriteDialog
          duplicate={sheet.duplicate}
          onConfirm={sheet.confirmOverwrite}
          onCancel={sheet.cancelOverwrite}
          loading={overwriting}
          error={sheet.overwriteError}
        />
      )}
    </>
  );
}
