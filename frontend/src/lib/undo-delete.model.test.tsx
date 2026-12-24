// @vitest-environment happy-dom

import { act, renderHook } from "@testing-library/react";
import fc from "fast-check";
import { NextIntlClientProvider } from "next-intl";
import type { ReactNode } from "react";
import { expect, it, vi } from "vitest";
import enMessages from "../../messages/en.json";
import {
  type ScheduleDeleteHandle,
  type UndoDeleteAPI,
  UndoDeleteProvider,
  useUndoDelete,
} from "./undo-delete";

let pathname = "/test";

vi.mock("next/navigation", () => ({
  usePathname: () => pathname,
}));

const { undoActions, dismiss } = vi.hoisted(() => ({
  undoActions: new Map<number, () => void>(),
  dismiss: vi.fn<(id: number) => void>(),
}));

vi.mock("sonner", () => ({
  toast: Object.assign(
    (_label: string, { action }: { action: { onClick: () => void } }) => {
      const id = undoActions.size + 1;
      undoActions.set(id, action.onClick);
      return id;
    },
    { dismiss },
  ),
}));

function wrapper({ children }: { children: ReactNode }) {
  return (
    <NextIntlClientProvider locale="en" messages={enMessages} timeZone="UTC">
      <UndoDeleteProvider>{children}</UndoDeleteProvider>
    </NextIntlClientProvider>
  );
}

const ids = ["a", "b", "c"] as const;

type Reservation = {
  id: (typeof ids)[number];
  retain: boolean;
  commitRejects: boolean;
  scheduledAt: number;
  state: "pending" | "committed" | "failed" | "superseded" | "undone";
};
type Model = { clock: number; reservations: Reservation[] };

type Real = {
  hook: ReturnType<typeof renderHook<UndoDeleteAPI, void>>;
  reservations: {
    handle: ScheduleDeleteHandle;
    toastId: number;
    commitDelete: ReturnType<typeof vi.fn>;
    optimisticRollback: ReturnType<typeof vi.fn>;
    onCommitFailed: ReturnType<typeof vi.fn>;
  }[];
};

function checkReservations(model: Model, real: Real) {
  expect(real.reservations).toHaveLength(model.reservations.length);
  for (const [i, { state }] of model.reservations.entries()) {
    const actual = real.reservations[i];
    if (!actual) throw new Error(`Missing reservation ${i}`);
    const committed = state === "committed" || state === "failed" || state === "superseded";
    expect(actual.commitDelete).toHaveBeenCalledTimes(committed ? 1 : 0);
    expect(actual.optimisticRollback).toHaveBeenCalledTimes(
      state === "undone" || state === "failed" ? 1 : 0,
    );
    expect(actual.onCommitFailed).toHaveBeenCalledTimes(state === "failed" ? 1 : 0);
    const dismissals = dismiss.mock.calls.filter(([id]) => id === actual.toastId);
    expect(dismissals).toHaveLength(state === "pending" ? 0 : 1);
  }

  for (const id of ids) {
    const pending = model.reservations.some((r) => r.id === id && r.state === "pending");
    expect(real.hook.result.current.isDeleting(id)).toBe(pending);
  }
}

function command(
  name: string,
  execute: (model: Model, real: Real) => void | Promise<void>,
  check: (model: Model) => boolean = () => true,
): fc.AsyncCommand<Model, Real> {
  return {
    check,
    async run(model, real) {
      await act(() => execute(model, real));
      await act(() => vi.advanceTimersByTimeAsync(0));
      checkReservations(model, real);
    },
    toString: () => name,
  };
}

function schedule(id: Reservation["id"], retain: boolean, commitRejects: boolean) {
  return command(`Schedule(${id}, ${retain}, ${commitRejects})`, (model, real) => {
    const commitDelete = commitRejects
      ? vi.fn().mockRejectedValue(new Error("Delete failed"))
      : vi.fn().mockResolvedValue(undefined);
    const optimisticRollback = vi.fn();
    const onCommitFailed = vi.fn();
    const handle = real.hook.result.current.scheduleDelete({
      id,
      label: "Card deleted",
      retainAcrossNavigation: retain,
      commitDelete,
      optimisticRollback,
      onCommitFailed,
    });
    real.reservations.push({
      handle,
      toastId: undoActions.size,
      commitDelete,
      optimisticRollback,
      onCommitFailed,
    });

    for (const reservation of model.reservations) {
      if (reservation.id === id && reservation.state === "pending") {
        reservation.state = "superseded";
      }
    }
    model.reservations.push({
      id,
      retain,
      commitRejects,
      scheduledAt: model.clock,
      state: "pending",
    });
  });
}

function undo(method: "UndoByHandle" | "UndoByToast", index: number) {
  return command(
    `${method}(${index})`,
    (model, real) => {
      const i = index % model.reservations.length;
      const reservation = model.reservations[i];
      const actual = real.reservations[i];
      if (!reservation || !actual) throw new Error(`Missing reservation ${i}`);
      if (method === "UndoByHandle") {
        actual.handle.undo();
      } else {
        const onClick = undoActions.get(actual.toastId);
        if (!onClick) throw new Error(`Missing action for toast ${actual.toastId}`);
        onClick();
      }
      if (reservation.state === "pending") reservation.state = "undone";
    },
    (model) => model.reservations.length > 0,
  );
}

function commitPending(model: Model, due: (reservation: Reservation) => boolean) {
  for (const reservation of model.reservations) {
    if (reservation.state === "pending" && due(reservation)) {
      reservation.state = reservation.commitRejects ? "failed" : "committed";
    }
  }
}

const commands = fc.commands(
  [
    fc
      .tuple(fc.constantFrom(...ids), fc.boolean(), fc.boolean())
      .map(([id, retain, rejects]) => schedule(id, retain, rejects)),
    fc.nat().map((i) => undo("UndoByHandle", i)),
    fc.nat().map((i) => undo("UndoByToast", i)),
    fc.integer({ min: 0, max: 6000 }).map((ms) =>
      command(`Advance(${ms})`, async (model) => {
        await vi.advanceTimersByTimeAsync(ms);
        model.clock += ms;
        commitPending(model, (r) => r.scheduledAt + 5000 <= model.clock);
      }),
    ),
    fc.constant(
      command("Flush", async (model, real) => {
        await real.hook.result.current.flushPendingDeletes();
        commitPending(model, () => true);
      }),
    ),
    fc.constant(
      command("Navigate", (model, real) => {
        pathname += "/next";
        real.hook.rerender();
        commitPending(model, (r) => !r.retain);
      }),
    ),
  ],
  { maxCommands: 30 },
);

it("matches the reservation model for any sequence of schedule, undo, time, flush and navigation (model-based property)", async () => {
  vi.useFakeTimers();
  const warn = vi.spyOn(console, "warn").mockImplementation(() => {});
  try {
    await fc.assert(
      fc.asyncProperty(commands, async (sequence) => {
        pathname = "/test";
        undoActions.clear();
        dismiss.mockClear();
        const hook = renderHook(useUndoDelete, { wrapper });
        const model: Model = { clock: 0, reservations: [] };
        const real: Real = { hook, reservations: [] };
        try {
          await fc.asyncModelRun(() => ({ model, real }), sequence);
        } finally {
          await act(() => hook.result.current.flushPendingDeletes());
          hook.unmount();
          for (const id of ids) expect(hook.result.current.isDeleting(id)).toBe(false);
          expect(vi.getTimerCount()).toBe(0);
        }
      }),
    );
  } finally {
    warn.mockRestore();
    vi.useRealTimers();
  }
}, 30_000);
