"use client";

import { useTranslations } from "next-intl";
import { useEffect } from "react";
import { useAddCardMutations } from "@/app/cardgroups/[id]/edit/cards/use-add-card-mutations";
import { AddCardSheetContent } from "@/components/cards/add-card-sheet-content";
import { FormSheet } from "@/components/ui/form-sheet";
import { useAddCardSheet } from "@/lib/cards/use-add-card-sheet";
import { FLAMINGO_EVENT, subscribeFlamingo } from "@/lib/events/flamingo-events";

/**
 * In-context "add card" drawer for the Learn screen. Mounted independently of
 * the swipe queue so the '+' works even when the queue is empty (AllCaughtUp).
 *
 * Opened by the `flamingo:add-card` event the LogoDrawer '+' button dispatches;
 * the listener calls preventDefault so the dispatcher skips its fallback
 * navigation. A created card is saved and the drawer closes — it surfaces in a
 * later session via FSRS scheduling, leaving the current swipe queue untouched.
 */
export function LearnAddCardSheet({ cardgroupId }: { cardgroupId: string }) {
  const t = useTranslations("Cards");
  // Learn has no cards-connection subscription of its own, so the create path
  // seeds the cardgroup's default-vars connection (`search: null`).
  const { createCard, creating, createError, resetCreateCard } = useAddCardMutations();
  const { open, dirty, validationError, openSheet, onOpenChange, onDirtyChange, handleCreate } =
    useAddCardSheet({
      createCard: (values) => createCard(cardgroupId, values),
      resetCreateCard,
      addFailedMessage: t("addFailed"),
      mode: "close-on-success",
    });

  useEffect(() => {
    return subscribeFlamingo(FLAMINGO_EVENT.addCard, (detail, event) => {
      if (detail?.cardgroupId !== cardgroupId) return;
      event.preventDefault();
      openSheet();
    });
  }, [cardgroupId, openSheet]);

  return (
    <FormSheet
      title={t("addCardSheetTitle")}
      open={open}
      onOpenChange={onOpenChange}
      submitting={creating}
      dirty={dirty}
      confirmOnDismiss
    >
      <AddCardSheetContent
        idPrefix="learn-add-card-"
        submit={handleCreate}
        submitting={creating}
        error={createError}
        validationError={validationError}
        onDirtyChange={onDirtyChange}
      />
    </FormSheet>
  );
}
