# Stabilize callback identity via `useRef` mirrors when the callback reads frequently-changing state

> Part of [`docs/frontend/typescript-conventions.md`](../typescript-conventions.md). See the index for related rules.

A `useCallback` whose body reads from a stateful value listed in its dep array gets a fresh identity every time that value changes. When the callback flows down to a child that subscribes to it (e.g. a global keydown listener or a memoized child component), the subscription is torn down and rebuilt on every state change. The legacy fix is to mirror the state into a ref, list the ref-owning effect as the only dep on the value, and have the callback read `ref.current`:

```tsx
// frontend/src/components/learn/swipe-card-stack.tsx — keydown listener
const activeCardRef = useRef(activeCard);
useEffect(() => {
  activeCardRef.current = activeCard;
}, [activeCard]);

// triggerSwipe stays stable across activeCard changes — no dep on activeCard.
const triggerSwipe = useCallback(
  (direction: SwipeDirection) => {
    if (!activeCardRef.current) return;
    onCardSwiped(activeCardRef.current, direction);
  },
  [onCardSwiped],
);

// keydown listener subscription does not re-register on every card.
useEffect(() => {
  function onKeyDown(event: KeyboardEvent) {
    if (!activeCardRef.current) return;
    /* ... */
  }
  window.addEventListener("keydown", onKeyDown);
  return () => window.removeEventListener("keydown", onKeyDown);
}, [triggerSwipe]);
```

When a callback updates the queue based on its previous value, use a state updater to keep the queue out of the callback's dependencies. In `frontend/src/app/learn/[cardgroupId]/use-learn-queue.ts`, `onSwipe` delegates to `applySwipe`, which removes the card using the latest queue:

```tsx
setQueue((current) => current.filter((candidate) => candidate.id !== card.id));
```

**Why:** `useCallback` identity is what React uses to decide whether a child needs to re-subscribe (`useEffect` dep arrays, `React.memo` shallow-equal). A callback that re-creates on every queue update propagates that churn down through every memoized consumer, defeating the memoization. The ref mirror is a one-line indirection that removes the value from the dep array without losing access to it. The `useEffect` that writes the ref is the only place the value is observed, and writes to a ref do not trigger renders or downstream re-subscriptions.

**How to apply:** any `useCallback` that (a) reads from frequently-changing state AND (b) flows to a consumer that re-subscribes on identity change should use a ref mirror. The trigger is "is the callback's identity load-bearing for a consumer's subscription?" — if the answer is yes, mirror. The IntersectionObserver case (cursor / search / hasNextPage triplet) is now documented as the legacy shape in [`docs/pagination/stabilise-request-next-page-ref-triplet.md`](../../pagination/stabilise-request-next-page-ref-triplet.md); the keydown case above uses the ref mirror outside an observer. Test the stability with a behavioural assertion (e.g. capture the callback in a `vi.fn()` wrapper and assert `toHaveBeenCalledTimes(1)` across multiple state updates) — see `frontend/src/app/learn/[cardgroupId]/learn-client.test.tsx` (`onCardSwiped` reference stability across swipes) and `frontend/src/components/learn/swipe-card-stack.test.tsx` (keydown listener stability across `activeCard` changes).

For React 19.2 `useEffectEvent` replacement guidance on Effect-owned subscriptions, see [`useEffectEvent` replaces ref mirrors for Effect-owned callbacks](useeffectevent-replaces-ref-mirror.md).
