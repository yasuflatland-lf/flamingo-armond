"use client";

import { useCallback, useState } from "react";
import { useSheetForm } from "@/lib/forms/use-sheet-form";
import type { CardFormValues, CreateCardOutcome } from "./card-mutation-outcomes";

type UseAddCardSheetInput = {
  /** Creates a card from the submitted form values. */
  createCard: (values: CardFormValues) => Promise<CreateCardOutcome>;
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
 * `close-on-success` closes the sheet.
 *
 * `validation` displays the returned field error. `unexpected` displays
 * `addFailedMessage` as an inline `front` error. `rejected` leaves the sheet
 * open for retry because the form displays `createError`.
 */
export function useAddCardSheet({
  createCard,
  resetCreateCard,
  addFailedMessage,
  mode,
}: UseAddCardSheetInput) {
  const [open, setOpen] = useState(false);
  const [dirty, onDirtyChange] = useState(false);
  const [addedCount, setAddedCount] = useState(0);
  const [createNonce, setCreateNonce] = useState(0);

  const { validationError, clearValidationError, run, setValidationError } = useSheetForm(
    useCallback(() => {
      onDirtyChange(false);
      if (mode === "close-on-success") {
        setOpen(false);
        return;
      }
      setAddedCount((count) => count + 1);
      setCreateNonce((nonce) => nonce + 1);
    }, [mode]),
  );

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
        resetCreateCard();
        onDirtyChange(false);
        clearValidationError();
        setAddedCount(0);
      }
    },
    [resetCreateCard, clearValidationError],
  );

  const handleCreate = useCallback(
    async (values: CardFormValues) => {
      resetCreateCard();
      const outcome = await run(() => createCard(values));
      if (outcome.status === "unexpected") {
        setValidationError({ field: "front", message: addFailedMessage });
      }
    },
    [resetCreateCard, run, setValidationError, createCard, addFailedMessage],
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
  };
}
