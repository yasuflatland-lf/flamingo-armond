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
  createCard: (values: CardFormValues) => Promise<CreateCardOutcome>;
  overwriteBack: (cardId: string, back: string) => Promise<CardMutationOutcome>;
  overwriteFailedMessage: string;
  resetCreateCard: () => void;
  addFailedMessage: string;
  mode: "continuous" | "close-on-success";
};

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
