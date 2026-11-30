"use client";

import { useCallback, useState } from "react";
import { useSheetForm } from "@/lib/forms/use-sheet-form";
import type {
  CardFormValues,
  CardMutationOutcome,
  CreateCardOutcome,
} from "./card-mutation-outcomes";
import { useDuplicateOverwrite } from "./use-duplicate-overwrite";

type UseAddCardSheetInput = {
  /** Creates a card from the submitted form values. */
  createCard: (values: CardFormValues) => Promise<CreateCardOutcome>;
  overwriteBack: (cardId: string, back: string) => Promise<CardMutationOutcome>;
  overwriteFailedMessage: string;
  /** Resets the create mutation's Apollo error and loading state. */
  resetCreateCard: () => void;
  /** Already-translated fallback shown when a create fails unexpectedly. */
  addFailedMessage: string;
  /** Controls whether a successful create keeps the sheet open or closes it. */
  mode: "continuous" | "close-on-success";
};

/**
 * Owns the add sheet's `open`, `dirty`, `validationError`, `addedCount`, and
 * `createNonce` state and routes create outcomes. On success, `continuous`
 * keeps the sheet open and increments `addedCount` and `createNonce`.
 * `close-on-success` closes the sheet. A duplicate offers an overwrite, which
 * clears or closes the form on success and preserves the add count.
 *
 * `validation` displays the returned field error. `unexpected` displays
 * `addFailedMessage` as an inline `front` error. `rejected` leaves the sheet
 * open for retry because the form displays `createError`.
 */
export function useAddCardSheet({
  createCard,
  overwriteBack,
  overwriteFailedMessage,
  resetCreateCard,
  addFailedMessage,
  mode,
}: UseAddCardSheetInput) {
  const [open, setOpen] = useState(false);
  const [dirty, onDirtyChange] = useState(false);
  const [addedCount, setAddedCount] = useState(0);
  const [createNonce, setCreateNonce] = useState(0);

  const finishSubmission = useCallback(() => {
    onDirtyChange(false);
    if (mode === "close-on-success") {
      setOpen(false);
      return;
    }
    setCreateNonce((nonce) => nonce + 1);
  }, [mode]);

  const { validationError, clearValidationError, run, setValidationError } = useSheetForm(
    useCallback(() => {
      if (mode === "continuous") setAddedCount((count) => count + 1);
      finishSubmission();
    }, [mode, finishSubmission]),
  );

  const { duplicate, offer, confirm, cancel, overwriting, overwriteError } = useDuplicateOverwrite({
    overwriteBack,
    overwriteFailedMessage,
    onOverwritten: finishSubmission,
  });

  const openSheet = useCallback(() => {
    resetCreateCard();
    clearValidationError();
    onDirtyChange(false);
    setAddedCount(0);
    setOpen(true);
  }, [resetCreateCard, clearValidationError]);

  const onOpenChange = useCallback(
    (nextOpen: boolean) => {
      setOpen(nextOpen);
      if (!nextOpen) {
        cancel();
        resetCreateCard();
        onDirtyChange(false);
        clearValidationError();
        setAddedCount(0);
      }
    },
    [cancel, resetCreateCard, clearValidationError],
  );

  const handleCreate = useCallback(
    async (values: CardFormValues) => {
      resetCreateCard();
      const outcome = await run(() => createCard(values));
      if (outcome.status === "duplicate") {
        offer({
          existingCardId: outcome.existingCardId,
          existingBack: outcome.existingBack,
          attemptedFront: values.front,
          attemptedBack: values.back,
        });
      } else if (outcome.status === "unexpected") {
        setValidationError({ field: "front", message: addFailedMessage });
      }
    },
    [resetCreateCard, run, offer, setValidationError, createCard, addFailedMessage],
  );

  return {
    open,
    dirty,
    addedCount,
    createNonce,
    validationError,
    openSheet,
    onOpenChange,
    onDirtyChange,
    handleCreate,
    duplicate,
    confirmOverwrite: confirm,
    cancelOverwrite: cancel,
    overwriting,
    overwriteError,
  };
}
