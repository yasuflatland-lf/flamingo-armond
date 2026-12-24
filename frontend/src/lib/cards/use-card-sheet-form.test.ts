// @vitest-environment happy-dom

import { act, renderHook } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { IntlWrapper } from "@/test/render-with-intl";
import enMessages from "../../../messages/en.json";
import type { CardMutationOutcome, CreateCardOutcome } from "./card-mutation-outcomes";
import { useCardSheetForm } from "./use-card-sheet-form";

function setup(overrides?: {
  createOutcome?: CreateCardOutcome;
  updateOutcome?: CardMutationOutcome;
}) {
  const createCard = vi.fn(
    async () => overrides?.createOutcome ?? ({ status: "success" } as const),
  );
  const updateCard = vi.fn(
    async () => overrides?.updateOutcome ?? ({ status: "success" } as const),
  );
  const resetCreateCard = vi.fn();
  const hook = renderHook(
    () =>
      useCardSheetForm({
        createCard,
        updateCard,
        overwriteBack: async () => ({ status: "success" }),
        overwriteFailedMessage: "Could not overwrite",
        resetCreateCard,
        addFailedMessage: "Could not add",
        saveFailedMessage: "Could not save",
      }),
    { wrapper: IntlWrapper },
  );
  return { ...hook, createCard, updateCard, resetCreateCard };
}

describe("useCardSheetForm", () => {
  it("starts closed and clean", () => {
    const { result } = setup();
    expect(result.current.addOpen).toBe(false);
    expect(result.current.addDirty).toBe(false);
    expect(result.current.editingId).toBeNull();
    expect(result.current.createValidationError).toBeNull();
    expect(result.current.rowValidationError).toBeNull();
  });

  it("openAddSheet opens the sheet and resets create state", () => {
    const { result, resetCreateCard } = setup();
    act(() => result.current.onAddDirtyChange(true));
    act(() => result.current.openAddSheet());
    expect(result.current.addOpen).toBe(true);
    expect(result.current.addDirty).toBe(false);
    expect(resetCreateCard).toHaveBeenCalled();
  });

  it("onAddDirtyChange mirrors the form's isDirty state onto the add-sheet dirty flag", () => {
    const { result } = setup();
    act(() => result.current.onAddDirtyChange(true));
    expect(result.current.addDirty).toBe(true);
    act(() => result.current.onAddDirtyChange(false));
    expect(result.current.addDirty).toBe(false);
  });

  it("handleCreate success keeps the sheet open and clears dirty", async () => {
    const { result } = setup({ createOutcome: { status: "success" } });
    act(() => result.current.openAddSheet());
    await act(async () => {
      await result.current.handleCreate({ front: "f", back: "b" });
    });
    expect(result.current.addOpen).toBe(true);
    expect(result.current.addDirty).toBe(false);
    expect(result.current.createValidationError).toBeNull();
  });

  it("handleCreate validation surfaces the translated field error", async () => {
    const { result } = setup({
      createOutcome: { status: "validation", field: "front", message: "duplicate" },
    });
    await act(async () => {
      await result.current.handleCreate({ front: "f", back: "b" });
    });
    expect(result.current.createValidationError).toEqual({
      field: "front",
      message: enMessages.Validation.rejected,
    });
    expect(result.current.createValidationError?.message).not.toBe("duplicate");
  });

  it("handleCreate unexpected falls back to the localized front error", async () => {
    const { result } = setup({ createOutcome: { status: "unexpected" } });
    await act(async () => {
      await result.current.handleCreate({ front: "f", back: "b" });
    });
    expect(result.current.createValidationError).toEqual({
      field: "front",
      message: "Could not add",
    });
  });

  it("handleCreate rejected sets no inline error (banner owns it)", async () => {
    const { result } = setup({
      createOutcome: { status: "rejected", error: new Error("network failure") },
    });
    await act(async () => {
      await result.current.handleCreate({ front: "f", back: "b" });
    });
    expect(result.current.createValidationError).toBeNull();
  });

  it("handleUpdate rejected sets no inline row error and keeps the sheet open", async () => {
    const { result } = setup({
      updateOutcome: { status: "rejected", error: new Error("network failure") },
    });
    act(() => result.current.beginEdit("card-1"));
    await act(async () => {
      await result.current.handleUpdate("card-1", { front: "f", back: "b" });
    });
    expect(result.current.rowValidationError).toBeNull();
    expect(result.current.editingId).toBe("card-1");
  });

  it("beginEdit selects the row and handleUpdate success clears it", async () => {
    const { result } = setup({ updateOutcome: { status: "success" } });
    act(() => result.current.beginEdit("card-1"));
    expect(result.current.editingId).toBe("card-1");
    await act(async () => {
      await result.current.handleUpdate("card-1", { front: "f", back: "b" });
    });
    expect(result.current.editingId).toBeNull();
  });

  it("handleUpdate validation surfaces the inline row error", async () => {
    const { result } = setup({
      updateOutcome: { status: "validation", field: "back", message: "required" },
    });
    act(() => result.current.beginEdit("card-1"));
    await act(async () => {
      await result.current.handleUpdate("card-1", { front: "f", back: "b" });
    });
    expect(result.current.rowValidationError).toEqual({
      field: "back",
      message: enMessages.Validation.rejected,
    });
    expect(result.current.rowValidationError?.message).not.toBe("required");
    expect(result.current.editingId).toBe("card-1");
  });

  it("handleUpdate unexpected falls back to the localized front error", async () => {
    const { result } = setup({ updateOutcome: { status: "unexpected" } });
    act(() => result.current.beginEdit("card-1"));
    await act(async () => {
      await result.current.handleUpdate("card-1", { front: "f", back: "b" });
    });
    expect(result.current.rowValidationError).toEqual({
      field: "front",
      message: "Could not save",
    });
  });

  it("onAddOpenChange(false) clears create state", async () => {
    const { result, resetCreateCard } = setup({
      createOutcome: { status: "validation", field: "front", message: "dup" },
    });
    act(() => result.current.openAddSheet());
    await act(async () => {
      await result.current.handleCreate({ front: "f", back: "b" });
    });
    expect(result.current.createValidationError).not.toBeNull();
    resetCreateCard.mockClear();
    act(() => result.current.onAddOpenChange(false));
    expect(result.current.addOpen).toBe(false);
    expect(result.current.addDirty).toBe(false);
    expect(result.current.createValidationError).toBeNull();
    expect(resetCreateCard).toHaveBeenCalled();
  });

  it("onEditOpenChange(false) clears the editing row", () => {
    const { result } = setup();
    act(() => result.current.beginEdit("card-1"));
    act(() => result.current.onEditOpenChange(false));
    expect(result.current.editingId).toBeNull();
    expect(result.current.rowValidationError).toBeNull();
  });
});

function setupContinuous(createResult: { status: string } = { status: "success" }) {
  return renderHook(
    () =>
      useCardSheetForm({
        createCard: vi.fn().mockResolvedValue(createResult),
        updateCard: vi.fn().mockResolvedValue({ status: "success" }),
        overwriteBack: async () => ({ status: "success" }),
        overwriteFailedMessage: "Could not overwrite",
        resetCreateCard: vi.fn(),
        addFailedMessage: "add failed",
        saveFailedMessage: "save failed",
      }),
    { wrapper: IntlWrapper },
  );
}

describe("useCardSheetForm continuous add", () => {
  it("keeps the sheet open and increments addedCount + createNonce on success", async () => {
    const { result } = setupContinuous({ status: "success" });
    act(() => result.current.openAddSheet());
    expect(result.current.addOpen).toBe(true);
    expect(result.current.addedCount).toBe(0);
    const nonce0 = result.current.createNonce;

    await act(async () => {
      await result.current.handleCreate({ front: "a", back: "b" });
    });
    expect(result.current.addOpen).toBe(true);
    expect(result.current.addedCount).toBe(1);
    expect(result.current.createNonce).not.toBe(nonce0);

    await act(async () => {
      await result.current.handleCreate({ front: "c", back: "d" });
    });
    expect(result.current.addedCount).toBe(2);
  });

  it("resets addedCount when the sheet is dismissed", async () => {
    const { result } = setupContinuous({ status: "success" });
    act(() => result.current.openAddSheet());
    await act(async () => {
      await result.current.handleCreate({ front: "a", back: "b" });
    });
    expect(result.current.addedCount).toBe(1);
    act(() => result.current.onAddOpenChange(false));
    expect(result.current.addedCount).toBe(0);
    expect(result.current.addOpen).toBe(false);
  });
});
