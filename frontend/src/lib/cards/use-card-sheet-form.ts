"use client";

import { useCallback, useState } from "react";
import { useSheetForm } from "@/lib/forms/use-sheet-form";
import type {
  CardFormValues,
  CardMutationOutcome,
  CreateCardOutcome,
} from "./card-mutation-outcomes";
import { useAddCardSheet } from "./use-add-card-sheet";

type UseCardSheetFormInput = {
  createCard: (values: CardFormValues) => Promise<CreateCardOutcome>;
  updateCard: (id: string, values: CardFormValues) => Promise<CardMutationOutcome>;
  resetCreateCard: () => void;
  addFailedMessage: string;
  saveFailedMessage: string;
};

/** Coordinates the continuous add sheet and single-row edit sheet on card lists. */
export function useCardSheetForm({
  createCard,
  updateCard,
  resetCreateCard,
  addFailedMessage,
  saveFailedMessage,
}: UseCardSheetFormInput) {
  const add = useAddCardSheet({
    createCard,
    resetCreateCard,
    addFailedMessage,
    mode: "continuous",
  });
  const [editingId, setEditingId] = useState<string | null>(null);
  const {
    validationError: rowValidationError,
    clearValidationError: clearUpdateError,
    run: runUpdate,
    setValidationError: setUpdateError,
  } = useSheetForm(useCallback(() => setEditingId(null), []));

  const onEditOpenChange = useCallback(
    (nextOpen: boolean) => {
      if (!nextOpen) {
        clearUpdateError();
        setEditingId(null);
      }
    },
    [clearUpdateError],
  );

  const beginEdit = useCallback(
    (id: string) => {
      clearUpdateError();
      setEditingId(id);
    },
    [clearUpdateError],
  );

  const handleUpdate = useCallback(
    async (id: string, values: CardFormValues) => {
      const outcome = await runUpdate(() => updateCard(id, values));
      if (outcome.status === "unexpected") {
        setUpdateError({ field: "front", message: saveFailedMessage });
      }
    },
    [runUpdate, setUpdateError, updateCard, saveFailedMessage],
  );

  return {
    addOpen: add.open,
    addDirty: add.dirty,
    addedCount: add.addedCount,
    createNonce: add.createNonce,
    onAddDirtyChange: add.onDirtyChange,
    editingId,
    createValidationError: add.validationError,
    rowValidationError,
    openAddSheet: add.openSheet,
    onAddOpenChange: add.onOpenChange,
    onEditOpenChange,
    beginEdit,
    handleCreate: add.handleCreate,
    handleUpdate,
  };
}
