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
  overwriteBack: (id: string, back: string) => Promise<CardMutationOutcome>;
  overwriteFailedMessage: string;
  updateCard: (id: string, values: CardFormValues) => Promise<CardMutationOutcome>;
  /** Resets the create mutation's Apollo error and loading state. */
  resetCreateCard: () => void;
  /** Already-translated fallback shown when a create fails unexpectedly. */
  addFailedMessage: string;
  /** Already-translated fallback shown when an update fails unexpectedly. */
  saveFailedMessage: string;
};

/**
 * Coordinates the add and edit sheets shared by the cardgroup and master-deck
 * card screens. Delegates add-sheet state and create outcome routing to
 * `useAddCardSheet` in `continuous` mode, which keeps the sheet open and
 * increments `addedCount` and `createNonce` on success.
 *
 * Tracks the editing row ID and its field-level validation error and closes
 * the edit sheet on a successful update. Both sheets map `unexpected` to an
 * inline `front` error. The caller supplies the mutation runners from
 * `useCardMutations` or `useMasterCardMutations` and the localized fallbacks.
 */
export function useCardSheetForm({
  createCard,
  overwriteBack,
  overwriteFailedMessage,
  updateCard,
  resetCreateCard,
  addFailedMessage,
  saveFailedMessage,
}: UseCardSheetFormInput) {
  const add = useAddCardSheet({
    createCard,
    overwriteBack,
    overwriteFailedMessage,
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
    duplicate: add.duplicate,
    confirmOverwrite: add.confirmOverwrite,
    cancelOverwrite: add.cancelOverwrite,
    overwriting: add.overwriting,
    overwriteError: add.overwriteError,
    handleUpdate,
  };
}
