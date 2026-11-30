// @vitest-environment happy-dom

import { act, cleanup, fireEvent, renderHook, screen } from "@testing-library/react";
import { NextIntlClientProvider } from "next-intl";
import type { ReactNode } from "react";
import { Toaster, toast } from "sonner";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import enMessages from "../../messages/en.json";
import { UndoDeleteProvider, useUndoDelete } from "./undo-delete";

vi.mock("next/navigation", () => ({
  usePathname: () => "/test",
}));

function wrapper({ children }: { children: ReactNode }) {
  return (
    <NextIntlClientProvider locale="en" messages={enMessages} timeZone="UTC">
      <UndoDeleteProvider>{children}</UndoDeleteProvider>
      <Toaster theme="light" />
    </NextIntlClientProvider>
  );
}

async function advanceTime(ms: number) {
  await act(async () => {
    await vi.advanceTimersByTimeAsync(ms);
  });
}

describe("useUndoDelete with Sonner", () => {
  let documentHidden: boolean;

  beforeEach(() => {
    vi.useFakeTimers();
    documentHidden = false;
    vi.spyOn(document, "hidden", "get").mockImplementation(() => documentHidden);
  });

  afterEach(() => {
    cleanup();
    toast.dismiss();
    vi.useRealTimers();
    vi.restoreAllMocks();
  });

  it.each([
    {
      name: "hovering the toaster",
      pause: (undoButton: HTMLElement) => {
        const toaster = undoButton.closest("ol[data-sonner-toaster]");
        if (!toaster) throw new Error("Expected the Sonner toaster");
        fireEvent.mouseEnter(toaster);
      },
    },
    {
      name: "a hidden document",
      pause: () => {
        documentHidden = true;
        fireEvent(document, new Event("visibilitychange"));
      },
    },
  ])(
    "$name pauses the toast, but commit at 5s still removes the Undo button",
    async ({ pause }) => {
      const { result } = renderHook(useUndoDelete, { wrapper });
      const commitDelete = vi.fn().mockResolvedValue(undefined);
      act(() => {
        result.current.scheduleDelete({
          id: "card-1",
          label: "Card deleted",
          optimisticRollback: vi.fn(),
          commitDelete,
        });
      });

      await advanceTime(0);
      const undoButton = screen.getByRole("button", { name: "Undo" });
      pause(undoButton);

      await advanceTime(4999);
      expect(commitDelete).not.toHaveBeenCalled();
      expect(undoButton).toBeInTheDocument();

      await advanceTime(1);
      expect(commitDelete).toHaveBeenCalledOnce();

      // Sonner processes dismissal across two animation frames, then starts its exit timer.
      await advanceTime(40);
      await advanceTime(200);
      expect(undoButton).not.toBeInTheDocument();
    },
  );
});
