# Frontend: delayed-DELETE undo toast, SwipeableRow, and useReducedMotion

> Part of [`frontend/CLAUDE.md`](../../frontend/CLAUDE.md). See the index for related chapters. Covers the sonner snackbar undo pattern, the mobile swipe-to-delete row component, and the `useReducedMotion` JS hook.

## Delayed-DELETE with sonner snackbar undo

### Why

Replace per-row `AlertDialog` confirms with an optimistic remove + 5-second delayed commit. The user never waits for a server round-trip on the success path; Undo cancels the timer locally without a server-side restore mutation. Bulk delete retains the `AlertDialog` confirm because rolling back N concurrent optimistic removes is disproportionately complex (see [Bulk delete keeps AlertDialog](#bulk-delete-keeps-alertdialog)).

### Architecture

**Toaster mount point.** `<Toaster richColors closeButton />` (from `frontend/src/components/ui/sonner.tsx`) mounts inside `<AppShell>` in `frontend/src/app/layout.tsx`. The placement is load-bearing: sonner requires a client rendering context, so the `Toaster` cannot live at the RSC layout level. `AppShell` is already the client-boundary component, so every authenticated route gets the toast container without an extra wrapper.

**`scheduleDelete` helper.** `frontend/src/lib/undo-delete.tsx` exports a React Context Provider (`UndoDeleteProvider`) and a `useUndoDelete()` hook that returns an `UndoDeleteAPI`:

```ts
scheduleDelete({
  id,             // unique key (e.g. entity UUID) — required, non-empty
  label,          // toast body text, e.g. "Card deleted"
  retainAcrossNavigation, // optional; defaults to false
  optimisticRollback,  // reinserts only the removed edge in each affected variant
  commitDelete,   // fires the real DELETE mutation; returns Promise<unknown>
  onCommitFailed, // optional; called with the rejection error after rollback
}): ScheduleDeleteHandle  // .undo() cancels this delete while it is pending
```

`UndoDeleteAPI` also exposes `flushPendingDeletes(): Promise<void>` and `pendingCount(): number` and `isDeleting(id: string): boolean`. Both return non-reactive snapshots. `isDeleting` stays true while the delete is pending or committing and clears on Undo or when the commit settles. Mount `<UndoDeleteProvider>` once near the app root (e.g. `providers.tsx`) and call `useUndoDelete()` inside the tree to access the API.

**Caller responsibility — sequencing:**

1. If the caller uses an error banner, clear it from a prior failed attempt (`setError(null)`) before applying any optimistic update. A banner left over from the previous attempt would mislead the user into thinking the new attempt also failed.
2. Apply the optimistic Apollo cache update (remove the edge, decrement `totalCount`) using `readQuery + writeQuery` for a single variant or `cache.modify` across cached variants. See [`.claude/rules/pagination.md` § "Frontend cache patterns"](../../.claude/rules/pagination.md#frontend-cache-patterns) for the "Connection delete" cache pattern.
3. Call `scheduleDelete(...)` with the rollback and commit closures. The helper does not touch the cache itself.
4. Undo works only while that delete's own entry is pending in the registry. It cancels the timer, dismisses the toast, and calls `optimisticRollback` to reinsert the removed edge if it is still absent.
5. When the five-second timer elapses, the provider removes the pending entry and dismisses its toast before calling `commitDelete()`. Rejection triggers `optimisticRollback` then `onCommitFailed`.

Sonner pauses toast auto-close while the toaster is hovered or interacted with, or while the document is hidden (`sonner@2.0.8`, `dist/index.mjs:667–672`). The toast keeps its five-second duration, and the provider's separate commit timer continues while auto-close is paused. Undo has no effect during the toast's exit animation once the entry is gone.

**Re-schedule guard.** A second call with the same `id` before the first timer elapses dismisses the prior toast and commits the prior delete immediately, then starts a new timer. The prior handle has no effect on the replacement. A `console.warn` fires for operator triage.

**Navigation flush.** A pathname change flushes pending deletes unless they set `retainAcrossNavigation: true`. Retained entries keep their original timers and Undo actions in the root provider. The `beforeunload` listener and explicit `flushPendingDeletes()` calls flush all pending entries. Flushing clears the selected entries and dismisses their toasts before their commits start. `flushPendingDeletes()` returns a promise that settles when all selected commits finish.

**Cardgroup deletes.** The list and detail screens use `useDeleteCardgroup`. It removes the deck from every cached list variant and schedules the mutation with navigation retention, including when the list cache is cold. The detail screen closes its confirmation dialog and navigates to the list immediately. On mount, the list filters pending and committing deck IDs from its SSR seed and adjusts `totalCount`. Undo or a rejected commit reinserts the removed edge in each recorded variant where it is still absent. A rejected commit also shows an error toast. A successful commit removes any matching edges that reappeared during the Undo window, evicts the entity, and runs cache garbage collection.

### Testing `useUndoDelete` with `renderHook` + wrapper

`useUndoDelete()` calls `useContext(UndoDeleteContext)` and throws if called outside `<UndoDeleteProvider>`. Testing it in isolation requires a React Context wrapper. Use `renderHook` from `@testing-library/react` with a `wrapper` option that renders `<UndoDeleteProvider>` around the hook:

```ts
import { renderHook, act } from "@testing-library/react";
import { UndoDeleteProvider, useUndoDelete } from "@/lib/undo-delete";

function wrapper({ children }: { children: React.ReactNode }) {
  return <UndoDeleteProvider>{children}</UndoDeleteProvider>;
}

it("scheduleDelete adds a pending entry", async () => {
  const { result } = renderHook(() => useUndoDelete(), { wrapper });
  expect(result.current.pendingCount()).toBe(0);
  act(() => {
    result.current.scheduleDelete({
      id: "card-1",
      label: "Card deleted",
      optimisticRollback: vi.fn(),
      commitDelete: vi.fn().mockResolvedValue(undefined),
    });
  });
  expect(result.current.pendingCount()).toBe(1);
});
```

**Why:** `renderHook` without a `wrapper` leaves the hook outside its Provider, causing the context read to return `undefined` and the hook to throw. The `wrapper` option is the idiomatic Testing Library way to mount a Provider for a hook test — it avoids wrapping the hook call in a full component and keeps the test focused on the hook's return value. The same `wrapper` pattern applies to any custom hook that reads from a React Context.

### Bulk delete keeps AlertDialog

Rolling back N concurrent optimistic removes (one per selected card) is more complex than the single-row case: the pre-delete snapshot grows with selection size and concurrent bulk + per-row interleaving creates hard-to-reason-about states. The cost/benefit favours an `AlertDialog` confirm for bulk delete paths.

---

## SwipeableRow for mobile swipe-to-delete

### Why

Mobile users expect a swipe gesture to reveal and commit a delete. Desktop uses a hover-visible Delete icon. `SwipeableRow` provides the mobile path without conflating it with the desktop affordance.

### Props and imperative handle

```ts
// frontend/src/components/cardgroups/swipeable-row.tsx
interface SwipeableRowProps {
  children: React.ReactNode;
  onDelete: () => void;
  disabled?: boolean;
  /**
   * Required (`string | null`) — pass null to accept the default "Delete" label,
   * or a contextual string (e.g. "Delete card") to override it.
   * See docs/frontend/typescript-conventions.md § "Required string | null
   * over optional ?: string | null".
   */
  ariaLabel: string | null;
}

interface SwipeableRowHandle {
  close(): void; // snap back to resting position
}
```

### Gesture thresholds

| Release fraction | Outcome |
|---|---|
| ≥ 40% of row width | Row flies off screen; `onDelete()` fires |
| < 40% or vertical | Snaps back; `onDelete()` not called |

Vertical scroll is never intercepted — the component detects horizontal vs. vertical movement and hands vertical gestures to the browser.

**Why a single commit threshold, not a half-open reveal.** A half-open state (swipe to 30–60% → button revealed → tap to confirm) forces the user to perform two distinct gestures for one action. Mobile users read the partial reveal as a broken gesture and abandon before tapping the button. A single threshold that commits on release — with a 5-second undo toast as the safety net — completes the delete in one gesture and keeps the recovery path clearly visible for the 5-second window. The half-open state also requires the parent to manage closing logic across rows; the single-threshold design eliminates it.

### Animation Promise: always commit on rejection

The fly-off animation (`Promise.all(api.start({ x: -rowWidth }))`) can be interrupted by a component unmount (e.g. fast navigation during the gesture). An empty `.catch(() => {})` silently drops the commit — `onDelete()` never fires, the undo timer never starts, and the user's gesture produces no effect with no feedback.

Always call `onComplete()` inside the `.catch` branch as well, and log a structured warning for triage:

```ts
.catch((err) => {
  console.warn("[swipeable-row] delete animation interrupted; committing anyway", {
    name: err instanceof Error ? err.name : "unknown",
  });
  onComplete(); // animation interrupted ≠ intent cancelled
});
```

### System entity guard: skip SwipeableRow for non-interactive rows

When a list contains both editable and system-owned entities (e.g. user-created roles vs. built-in `admin`/`general` roles), only editable rows get the swipe wrapper. System rows render as non-interactive markup — no `SwipeableRow`, no Trash icon, no delete button. The `isSystem` flag is the branching criterion; applying `SwipeableRow` to a system row would expose a gesture that fires `onDelete()` against a protected entity, relying solely on a server rejection rather than preventing the gesture at the UI layer.

```tsx
if (isSystem) {
  return <li className="opacity-60">{/* name + "System role" caption, no affordances */}</li>;
}
return (
  <SwipeableRow onDelete={...} ariaLabel={...}>
    <li className="group ...">...</li>
  </SwipeableRow>
);
```

### `disabled` and reduced-motion behaviour

- `disabled={true}` (e.g. when `selectedIds.size > 0` or the row is being edited) turns off the gesture entirely so selection-mode checkboxes receive touch events without interference.
- When `prefers-reduced-motion: reduce` is active, `SwipeableRow` renders its `children` directly (no animated wrapper). The parent is responsible for a visible delete affordance in that case (e.g. making the hover Delete icon always-visible). See [useReducedMotion](#usereducedmotion-js-hook).

### Parent responsibility: close other rows on activation

Maintain a `Map<id, RefObject<SwipeableRowHandle>>` and call `.close()` on every other row when a row is tapped-to-edit or when the user interacts with a different row:

```ts
rowRefs.forEach((ref, rowId) => {
  if (rowId !== activatedId) ref.current?.close();
});
```

---

## `useReducedMotion` JS hook

`frontend/src/lib/use-reduced-motion.ts` exports:

```ts
function useReducedMotion(): boolean
```

Returns `true` when `(prefers-reduced-motion: reduce)` is active; updates reactively via a `MediaQueryList` `change` listener so a user who toggles the OS setting mid-session sees the effect immediately. Returns `false` in SSR environments where `window` is not defined.

### Why a JS hook over Tailwind `motion-reduce:` classes

CSS `motion-reduce:` classes suppress visual transitions but cannot disable gesture handlers or autoclose timers — both of which are non-visual side effects. The hook lets `SwipeableRow` skip the animated layer entirely (not just restyle it), and downstream components can read the same reactive boolean to disable autoclose timers or animated scroll-into-view calls.

### How to apply

Any motion-driven interaction component with a non-visual side effect (gesture commit, autoclose timer, `scrollIntoView`) should import `useReducedMotion` and branch on its return value. Pure-visual animation (fade-in, slide-in) can use either the hook or Tailwind's `motion-reduce:` class; prefer the Tailwind class when no non-visual side effect exists, to keep the component free of a hook dependency.
