"use client";

import { useCallback, useState } from "react";
import { useSheetForm } from "@/lib/forms/use-sheet-form";
import type { CardFormValues, CreateCardOutcome } from "./card-mutation-outcomes";

type UseAddCardSheetInput = {
  createCard: (values: CardFormValues) => Promise<CreateCardOutcome>;
  resetCreateCard: () => void;
  addFailedMessage: string;
  mode: "continuous" | "close-on-success";
};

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
