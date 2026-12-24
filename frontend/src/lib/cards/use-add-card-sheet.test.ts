// @vitest-environment happy-dom

import { act, renderHook } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { IntlWrapper } from "@/test/render-with-intl";
import enMessages from "../../../messages/en.json";
import type { CreateCardOutcome } from "./card-mutation-outcomes";
import { useAddCardSheet } from "./use-add-card-sheet";

function openSheet(mode: "continuous" | "close-on-success", outcome: CreateCardOutcome) {
  const resetCreateCard = vi.fn();
  const { result } = renderHook(
    () =>
      useAddCardSheet({
        createCard: async () => outcome,
        overwriteBack: async () => ({ status: "success" }),
        overwriteFailedMessage: "Could not overwrite",
        resetCreateCard,
        addFailedMessage: "Could not add",
        mode,
      }),
    { wrapper: IntlWrapper },
  );
  act(() => result.current.openSheet());
  act(() => result.current.onDirtyChange(true));
  return { result, resetCreateCard };
}

describe("useAddCardSheet", () => {
  it.each([
    ["continuous", true, 1],
    ["close-on-success", false, 0],
  ] as const)("handles success in %s mode", async (mode, open, count) => {
    const { result } = openSheet(mode, { status: "success" });

    await act(() => result.current.handleCreate({ front: "a", back: "b" }));

    expect(result.current).toMatchObject({
      open,
      dirty: false,
      addedCount: count,
      createNonce: count,
      validationError: null,
    });
  });

  it.each([
    ["continuous", true, 1],
    ["close-on-success", false, 0],
  ] as const)("handles duplicate overwrite in %s mode", async (mode, open, nonce) => {
    const { result } = openSheet(mode, {
      status: "duplicate",
      existingCardId: "existing",
      existingBack: "old",
    });

    await act(() => result.current.handleCreate({ front: "a", back: "b" }));

    expect(result.current).toMatchObject({
      addedCount: 0,
      createNonce: 0,
      duplicate: {
        existingCardId: "existing",
        existingBack: "old",
        attemptedFront: "a",
        attemptedBack: "b",
      },
    });

    await act(() => result.current.confirmOverwrite());

    expect(result.current).toMatchObject({
      open,
      dirty: false,
      duplicate: null,
      addedCount: 0,
      createNonce: nonce,
    });
  });

  it("places the fallback message on front after an unexpected outcome", async () => {
    const { result } = openSheet("close-on-success", { status: "unexpected" });

    await act(() => result.current.handleCreate({ front: "a", back: "b" }));

    expect(result.current.open).toBe(true);
    expect(result.current.validationError).toEqual({ field: "front", message: "Could not add" });
  });

  it("keeps the sheet open and dirty after a rejection without adding a validation error", async () => {
    const { result } = openSheet("close-on-success", {
      status: "rejected",
      error: new Error("network failure"),
    });

    await act(() => result.current.handleCreate({ front: "a", back: "b" }));

    expect(result.current).toMatchObject({
      open: true,
      dirty: true,
      addedCount: 0,
      createNonce: 0,
      validationError: null,
    });
  });

  it("clears validation and resets the mutation when dismissed", async () => {
    const { result, resetCreateCard } = openSheet("close-on-success", {
      status: "validation",
      field: "front",
      message: "Already exists",
    });
    await act(() => result.current.handleCreate({ front: "a", back: "b" }));
    expect(result.current.validationError).toEqual({
      field: "front",
      message: enMessages.Validation.rejected,
    });
    expect(result.current.validationError?.message).not.toBe("Already exists");
    resetCreateCard.mockClear();

    act(() => result.current.onOpenChange(false));

    expect(result.current).toMatchObject({ open: false, dirty: false, validationError: null });
    expect(resetCreateCard).toHaveBeenCalledOnce();
  });
});
