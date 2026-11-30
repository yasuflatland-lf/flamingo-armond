"use client";

/**
 * Delayed-DELETE helper with a 5-second undo window.
 *
 * The pending-delete registry is held in a React Context so it is scoped to
 * the Provider instance rather than module scope. Mount <UndoDeleteProvider>
 * once near the app root (e.g. providers.tsx) and consume via useUndoDelete().
 *
 * Behaviour:
 * - The caller applies the optimistic Apollo cache update before scheduling.
 * - Undo works only while its own entry is pending in the registry. It
 *   cancels the timer, dismisses the toast, and invokes optimisticRollback.
 * - After 5 seconds, the timer removes the pending entry and dismisses its
 *   toast before calling commitDelete, even if Sonner has paused auto-close.
 *   On rejection, optimisticRollback runs before onCommitFailed.
 * - Pathname changes flush pending deletes unless they opt into retention.
 *   beforeunload flushes all pending deletes. Flushing removes
 *   their entries, dismisses their toasts, and starts their commits immediately.
 */

import { usePathname } from "next/navigation";
import { useTranslations } from "next-intl";
import {
  createContext,
  type ReactNode,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useRef,
} from "react";
import { toast } from "sonner";

/** Duration of the undo window in milliseconds. */
const UNDO_DELAY_MS = 5000;

interface PendingDelete {
  id: string;
  retainAcrossNavigation: boolean;
  timerId: ReturnType<typeof setTimeout>;
  toastId: string | number | undefined;
  commitDelete: () => Promise<unknown>;
  optimisticRollback: () => void;
  onCommitFailed?: (err: unknown) => void;
}

export interface ScheduleDeleteOptions {
  /** Unique key for this delete (e.g. the entity ID). A second call with the
   *  same id replaces any existing pending delete for that id. */
  id: string;
  /** Human-readable label for the toast, e.g. "Card deleted". */
  label: string;
  /** Keep the Undo window open after a pathname change. Defaults to false. */
  retainAcrossNavigation?: boolean;
  /** Restore the optimistic change on Undo or commit failure. */
  optimisticRollback: () => void;
  /** Fires the real DELETE mutation. Called after the undo window elapses. */
  commitDelete: () => Promise<unknown>;
  /** Optional: called with the rejection error when commitDelete rejects.
   *  optimisticRollback is always invoked before this. */
  onCommitFailed?: (err: unknown) => void;
}

/** Return value from scheduleDelete. */
export interface ScheduleDeleteHandle {
  /** Cancel this delete and invoke optimisticRollback if it is still pending. */
  undo(): void;
}

/** Public API returned by useUndoDelete() for the nearest provider. */
export interface UndoDeleteAPI {
  scheduleDelete(opts: ScheduleDeleteOptions): ScheduleDeleteHandle;
  flushPendingDeletes(): Promise<void>;
  pendingCount(): number;
  /** Non-reactive snapshot of whether this ID is pending or committing. */
  isDeleting(id: string): boolean;
}

const UndoDeleteContext = createContext<UndoDeleteAPI | null>(null);

/** Mount once near the app root (e.g. providers.tsx) to make useUndoDelete()
 *  available throughout the tree. The Provider centralises the beforeunload and
 *  pathname-change flush listeners; nesting two providers creates independent
 *  registries, each with its own listeners. */
export function UndoDeleteProvider({ children }: { children: ReactNode }) {
  const pendingRef = useRef<Map<string, PendingDelete>>(new Map());
  const committingRef = useRef(new Set<PendingDelete>());
  const pathname = usePathname();
  const previousPathnameRef = useRef(pathname);
  // The toast's "Undo" action label is Provider-owned UI chrome (the toast
  // title `label` is caller-supplied content). Resolve it here so every caller
  // gets the localized label without threading it through scheduleDelete.
  const t = useTranslations("Common");
  const undoLabel = t("undo");

  const startCommit = useCallback((entry: PendingDelete) => {
    clearTimeout(entry.timerId);
    committingRef.current.add(entry);
    pendingRef.current.delete(entry.id);
  }, []);

  const flushDeletes = useCallback(
    async (includeRetained: boolean): Promise<void> => {
      // Move all selected entries out of the registry before invoking any commits.
      const entries = Array.from(pendingRef.current.values()).filter(
        (entry) => includeRetained || !entry.retainAcrossNavigation,
      );
      for (const entry of entries) startCommit(entry);
      await Promise.allSettled(
        entries.map(async (entry) => {
          if (entry.toastId !== undefined) toast.dismiss(entry.toastId);
          try {
            await entry.commitDelete();
          } catch (commitErr) {
            try {
              entry.optimisticRollback();
            } catch (rollbackErr) {
              console.warn("[undo-delete] optimisticRollback threw during flush", {
                errName: rollbackErr instanceof Error ? rollbackErr.name : "unknown",
              });
            }
            entry.onCommitFailed?.(commitErr);
          } finally {
            committingRef.current.delete(entry);
          }
        }),
      );
    },
    [startCommit],
  );

  const flushPendingDeletes = useCallback(() => flushDeletes(true), [flushDeletes]);

  const cancelPending = useCallback((id: string, expectedEntry?: PendingDelete): boolean => {
    const entry = pendingRef.current.get(id);
    if (!entry || (expectedEntry !== undefined && entry !== expectedEntry)) return false;
    clearTimeout(entry.timerId);
    pendingRef.current.delete(id);
    return true;
  }, []);

  const scheduleDelete = useCallback(
    (opts: ScheduleDeleteOptions): ScheduleDeleteHandle => {
      const { id, label, optimisticRollback, commitDelete, onCommitFailed } = opts;

      if (!id) {
        throw new Error("undo-delete: id must be a non-empty string");
      }

      const existing = pendingRef.current.get(id);
      if (existing !== undefined) {
        console.warn(
          "[undo-delete] re-scheduling pending id; committing prior delete immediately",
          {
            id,
          },
        );
        startCommit(existing);
        if (existing.toastId !== undefined) toast.dismiss(existing.toastId);
        // onCommitFailed of the prior entry is deliberately NOT called here: the
        // new schedule is the authoritative intent, the item is already removed from
        // the user's view, and surfacing a banner would be misleading with no retry path.
        void (async () => {
          try {
            await existing.commitDelete();
          } catch (err) {
            console.warn("[undo-delete] prior pending delete commit failed on re-schedule", {
              id,
              errName: err instanceof Error ? err.name : "unknown",
            });
          } finally {
            committingRef.current.delete(existing);
          }
        })();
      }

      let toastId: PendingDelete["toastId"];
      let entry: PendingDelete;

      const commit = async () => {
        if (pendingRef.current.get(id) !== entry) return;
        startCommit(entry);
        if (toastId !== undefined) toast.dismiss(toastId);
        try {
          await commitDelete();
        } catch (commitErr) {
          try {
            optimisticRollback();
          } catch (rollbackErr) {
            console.warn("[undo-delete] optimisticRollback threw during commit failure", {
              id,
              errName: rollbackErr instanceof Error ? rollbackErr.name : "unknown",
            });
          }
          onCommitFailed?.(commitErr);
        } finally {
          committingRef.current.delete(entry);
        }
      };

      const timerId = setTimeout(commit, UNDO_DELAY_MS);

      const handle: ScheduleDeleteHandle = {
        undo() {
          if (!cancelPending(id, entry)) return;
          if (toastId !== undefined) toast.dismiss(toastId);
          optimisticRollback();
        },
      };

      toastId = toast(label, {
        duration: UNDO_DELAY_MS,
        action: {
          label: undoLabel,
          onClick: () => handle.undo(),
        },
      });

      entry = {
        id,
        retainAcrossNavigation: opts.retainAcrossNavigation ?? false,
        timerId,
        toastId,
        commitDelete,
        optimisticRollback,
        onCommitFailed,
      };
      pendingRef.current.set(id, entry);

      return handle;
    },
    [cancelPending, startCommit, undoLabel],
  );

  // Returns a point-in-time snapshot. Not reactive — the value does not trigger
  // re-renders. Intended for testing and the beforeunload guard.
  const pendingCount = useCallback((): number => {
    return pendingRef.current.size;
  }, []);

  const isDeleting = useCallback((id: string): boolean => {
    if (pendingRef.current.has(id)) return true;
    for (const entry of committingRef.current) {
      if (entry.id === id) return true;
    }
    return false;
  }, []);

  // Retained entries keep their original timers while the provider stays mounted.
  useEffect(() => {
    if (previousPathnameRef.current === pathname) return;
    const prev = previousPathnameRef.current;
    previousPathnameRef.current = pathname;
    void flushDeletes(false).catch((err) => {
      console.warn("[UndoDeleteProvider] flushPendingDeletes on pathname change failed", {
        from: prev,
        to: pathname,
        errName: err instanceof Error ? err.name : "unknown",
      });
    });
  }, [pathname, flushDeletes]);

  // Browser-level navigation safety net. Most browsers cancel pending fetch
  // requests when beforeunload fires, so these DELETEs are NOT guaranteed to
  // reach the server. The console.warn surfaces the discard for operators.
  // navigator.sendBeacon is not a viable alternative: it only supports anonymous
  // POSTs and cannot attach the Authorization header this app's GraphQL endpoint requires.
  useEffect(() => {
    function onBeforeUnload() {
      if (pendingRef.current.size === 0) return;
      console.warn(
        "[UndoDeleteProvider] flushPendingDeletes on beforeunload — may be cancelled by browser",
      );
      void flushPendingDeletes();
    }
    window.addEventListener("beforeunload", onBeforeUnload);
    return () => window.removeEventListener("beforeunload", onBeforeUnload);
  }, [flushPendingDeletes]);

  const api = useMemo(
    () => ({ scheduleDelete, flushPendingDeletes, pendingCount, isDeleting }),
    [scheduleDelete, flushPendingDeletes, pendingCount, isDeleting],
  );

  return <UndoDeleteContext.Provider value={api}>{children}</UndoDeleteContext.Provider>;
}

/** Returns the UndoDeleteAPI from the nearest UndoDeleteProvider.
 *  Throws if called outside a provider tree. */
export function useUndoDelete(): UndoDeleteAPI {
  const ctx = useContext(UndoDeleteContext);
  if (!ctx) throw new Error("useUndoDelete must be called inside <UndoDeleteProvider>");
  return ctx;
}
