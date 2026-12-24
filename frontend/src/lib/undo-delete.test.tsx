// @vitest-environment happy-dom

import { act, renderHook } from "@testing-library/react";
import { NextIntlClientProvider } from "next-intl";
import type { ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import enMessages from "../../messages/en.json";
import { UndoDeleteProvider, useUndoDelete } from "./undo-delete";

let pathname = "/test";

vi.mock("next/navigation", () => ({
  usePathname: () => pathname,
}));

let toastIdCounter = 0;

const { mockToastDismiss } = vi.hoisted(() => ({
  mockToastDismiss: vi.fn(),
}));

vi.mock("sonner", () => {
  const toastFn = vi.fn(() => ++toastIdCounter) as ReturnType<typeof vi.fn> & {
    dismiss: ReturnType<typeof vi.fn>;
  };
  toastFn.dismiss = mockToastDismiss;
  return { toast: toastFn };
});

function wrapper({ children }: { children: ReactNode }) {
  return (
    <NextIntlClientProvider locale="en" messages={enMessages} timeZone="UTC">
      <UndoDeleteProvider>{children}</UndoDeleteProvider>
    </NextIntlClientProvider>
  );
}

function makeOpts(
  overrides: Partial<Parameters<ReturnType<typeof useUndoDelete>["scheduleDelete"]>[0]> = {},
) {
  const commitDelete = vi.fn().mockResolvedValue(undefined);
  const optimisticRollback = vi.fn();
  const onCommitFailed = vi.fn();

  return {
    id: "card-1",
    label: "Card deleted",
    commitDelete,
    optimisticRollback,
    onCommitFailed,
    ...overrides,
  } as const;
}

describe("useUndoDelete — scheduleDelete", () => {
  beforeEach(() => {
    vi.useFakeTimers();
    toastIdCounter = 0;
    mockToastDismiss.mockReset();
  });

  afterEach(async () => {
    await act(async () => {
      await vi.runAllTimersAsync();
    });
    vi.useRealTimers();
  });

  it("commit dismisses the toast with the id returned by toast()", async () => {
    const { result } = renderHook(useUndoDelete, { wrapper });
    const opts = makeOpts();

    act(() => {
      result.current.scheduleDelete(opts);
    });

    await act(async () => {
      await vi.advanceTimersByTimeAsync(5000);
    });

    expect(mockToastDismiss).toHaveBeenCalledExactlyOnceWith(1);
    expect(opts.commitDelete).toHaveBeenCalledOnce();
    expect(opts.optimisticRollback).not.toHaveBeenCalled();
  });

  it("throws synchronously when id is an empty string", () => {
    const { result } = renderHook(useUndoDelete, { wrapper });
    const opts = makeOpts({ id: "" });
    expect(() => {
      act(() => {
        result.current.scheduleDelete(opts);
      });
    }).toThrow("undo-delete: id must be a non-empty string");
  });

  describe("re-scheduling the same id", () => {
    it("immediately commits the prior pending delete and starts a fresh timer", async () => {
      const warnSpy = vi.spyOn(console, "warn").mockImplementation(() => {});
      const { result } = renderHook(useUndoDelete, { wrapper });

      const commitA = vi.fn().mockResolvedValue(undefined);
      const rollbackA = vi.fn();

      const commitB = vi.fn().mockResolvedValue(undefined);
      const rollbackB = vi.fn();

      act(() => {
        result.current.scheduleDelete({
          id: "dup-id",
          label: "First delete",
          commitDelete: commitA,
          optimisticRollback: rollbackA,
        });
      });

      expect(commitA).not.toHaveBeenCalled();

      act(() => {
        result.current.scheduleDelete({
          id: "dup-id",
          label: "Second delete",
          commitDelete: commitB,
          optimisticRollback: rollbackB,
        });
      });

      await act(async () => {
        await Promise.resolve();
      });

      expect(commitA).toHaveBeenCalledOnce();
      expect(mockToastDismiss).toHaveBeenCalledWith(1);
      expect(rollbackA).not.toHaveBeenCalled();

      expect(warnSpy).toHaveBeenCalledWith(
        "[undo-delete] re-scheduling pending id; committing prior delete immediately",
        expect.objectContaining({ id: "dup-id" }),
      );

      expect(commitB).not.toHaveBeenCalled();

      await act(async () => {
        await vi.runAllTimersAsync();
      });

      expect(commitB).toHaveBeenCalledOnce();
      expect(rollbackB).not.toHaveBeenCalled();

      warnSpy.mockRestore();
    });

    it("does NOT invoke onCommitFailed but does warn when prior commitDelete rejects on re-schedule", async () => {
      const warnSpy = vi.spyOn(console, "warn").mockImplementation(() => {});
      const { result } = renderHook(useUndoDelete, { wrapper });

      const priorError = new Error("prior commit failed");
      const commitA = vi.fn().mockRejectedValue(priorError);
      const rollbackA = vi.fn();
      const failedA = vi.fn();

      act(() => {
        result.current.scheduleDelete({
          id: "dup-reject",
          label: "First delete",
          commitDelete: commitA,
          optimisticRollback: rollbackA,
          onCommitFailed: failedA,
        });
      });

      act(() => {
        result.current.scheduleDelete({
          id: "dup-reject",
          label: "Second delete",
          commitDelete: vi.fn().mockResolvedValue(undefined),
          optimisticRollback: vi.fn(),
        });
      });

      await act(async () => {
        await Promise.resolve();
      });

      expect(commitA).toHaveBeenCalledOnce();
      expect(rollbackA).not.toHaveBeenCalled();
      expect(failedA).not.toHaveBeenCalled();

      expect(warnSpy).toHaveBeenCalledWith(
        "[undo-delete] prior pending delete commit failed on re-schedule",
        expect.objectContaining({ id: "dup-reject", errName: priorError.name }),
      );

      await act(async () => {
        await vi.runAllTimersAsync();
      });

      warnSpy.mockRestore();
    });
  });
});

describe("useUndoDelete — flushPendingDeletes", () => {
  beforeEach(() => {
    vi.useFakeTimers();
    pathname = "/test";
    toastIdCounter = 0;
    mockToastDismiss.mockReset();
  });

  afterEach(() => {
    pathname = "/test";
    vi.useRealTimers();
  });

  it("retainAcrossNavigation entries survive a pathname change and still commit at 5s", async () => {
    const { result, rerender } = renderHook(useUndoDelete, { wrapper });
    const retained = makeOpts({ id: "retained", retainAcrossNavigation: true });
    const ordinary = makeOpts({ id: "ordinary" });
    result.current.scheduleDelete(retained);
    result.current.scheduleDelete(ordinary);
    await act(() => vi.advanceTimersByTimeAsync(1000));

    pathname = "/next";
    rerender();

    expect(ordinary.commitDelete).toHaveBeenCalledOnce();
    expect(retained.commitDelete).not.toHaveBeenCalled();
    expect(result.current.pendingCount()).toBe(1);
    expect(mockToastDismiss.mock.calls).toEqual([[2]]);
    await act(() => vi.advanceTimersByTimeAsync(3999));
    expect(retained.commitDelete).not.toHaveBeenCalled();
    await act(() => vi.advanceTimersByTimeAsync(1));
    expect(retained.commitDelete).toHaveBeenCalledOnce();
  });

  it("beforeunload still flushes retained entries", async () => {
    const { result } = renderHook(useUndoDelete, { wrapper });
    const retained = makeOpts({ retainAcrossNavigation: true });
    result.current.scheduleDelete(retained);

    await act(async () => {
      window.dispatchEvent(new Event("beforeunload"));
    });

    expect(retained.commitDelete).toHaveBeenCalledOnce();
    expect(result.current.pendingCount()).toBe(0);
  });

  it.each(["success", "failure"])(
    "isDeleting tracks pending, in-flight, and undone deletes on commit %s",
    async (outcome) => {
      const { result } = renderHook(useUndoDelete, { wrapper });
      let settleCommit: () => void = () => {
        throw new Error("Commit has not started");
      };
      const opts = makeOpts({
        commitDelete: vi.fn(
          () =>
            new Promise<void>((resolve, reject) => {
              settleCommit =
                outcome === "success" ? resolve : () => reject(new Error("Delete failed"));
            }),
        ),
      });

      expect(result.current.isDeleting(opts.id)).toBe(false);
      const handle = result.current.scheduleDelete(opts);
      expect(result.current.isDeleting(opts.id)).toBe(true);
      handle.undo();
      expect(result.current.isDeleting(opts.id)).toBe(false);

      result.current.scheduleDelete(opts);
      await act(() => vi.advanceTimersByTimeAsync(5000));
      expect(opts.commitDelete).toHaveBeenCalledOnce();
      expect(result.current.pendingCount()).toBe(0);
      expect(result.current.isDeleting(opts.id)).toBe(true);

      await act(async () => {
        settleCommit();
      });
      expect(result.current.isDeleting(opts.id)).toBe(false);
    },
  );

  it("concurrent flush calls do not double-commit the same item", async () => {
    const { result } = renderHook(useUndoDelete, { wrapper });
    const opts = makeOpts({ id: "flush-once" });

    act(() => {
      result.current.scheduleDelete(opts);
    });

    await act(async () => {
      await Promise.all([
        result.current.flushPendingDeletes(),
        result.current.flushPendingDeletes(),
      ]);
    });

    expect(opts.commitDelete).toHaveBeenCalledOnce();
  });
});

describe("useUndoDelete — error when called outside Provider", () => {
  it("throws when used without UndoDeleteProvider", () => {
    const consoleSpy = vi.spyOn(console, "error").mockImplementation(() => {});
    expect(() => {
      renderHook(useUndoDelete);
    }).toThrow("useUndoDelete must be called inside <UndoDeleteProvider>");
    consoleSpy.mockRestore();
  });
});
