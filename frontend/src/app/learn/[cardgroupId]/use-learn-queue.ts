import { useApolloClient, useMutation } from "@apollo/client/react";
import { useTranslations } from "next-intl";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { RATING_META, SWIPE_RATING, type SwipeDirection } from "@/components/learn/types";
import type { HandleSwipeInput, LearnNextDueCardsQuery } from "@/generated/graphql";
import { getBackendErrorBanner } from "@/lib/apollo/errors";
import { learnDayKey } from "@/lib/learn/learn-day";
import {
  HandleSwipeMutation,
  LEARN_PAGE_LIMIT,
  LearnNextDueCardsQuery as LearnNextDueCardsDocument,
} from "../queries";
import {
  type CompletionCheck,
  type LearnQueueStatus,
  learnQueueStatus,
  mergePrefetchedCards,
} from "./learn-queue";

export type LearnCard = LearnNextDueCardsQuery["learnNextDueCards"][number];
type Rating = HandleSwipeInput["rating"];
/**
 * When `queue.length` falls to this value (or below) and is still non-zero,
 * the background prefetch effect fires another `LearnNextDueCards` request
 * to keep the swipe queue full ahead of the user.
 */
export const PREFETCH_THRESHOLD = 5;

function ratingFromDirection(direction: SwipeDirection): Rating {
  return SWIPE_RATING[RATING_META[direction].tone];
}

export interface UseLearnQueueInput {
  cardgroupId: string;
  initialCards: LearnCard[];
  /** Localized Learn.swipeSaveFailed. */
  swipeSaveFailedMessage: string;
}

export interface LearnQueue {
  status: LearnQueueStatus;
  /** Backend banner of the failed check, or null when it carried none. */
  completionCheckError: string | null;
  /** Runs the completion check again. Does nothing unless status is "check-failed". */
  retryCompletionCheck: () => void;
  queue: LearnCard[];
  completedCount: number;
  /** localError ?? getBackendErrorBanner(handleSwipe error) */
  errorMessage: string | null;
  /** Re-submits the held failed swipe with its original rating, or null when none is held. */
  retryFailedSwipe: (() => void) | null;
  /** Stable identity (the existing identity-stability tests must keep passing). */
  onSwipe: (card: LearnCard, direction: SwipeDirection) => Promise<void>;
}

export function useLearnQueue({
  cardgroupId,
  initialCards,
  swipeSaveFailedMessage,
}: UseLearnQueueInput): LearnQueue {
  const client = useApolloClient();
  const tRetry = useTranslations("LearnSwipeRetry");
  const [{ queue, check }, setSession] = useState<{ queue: LearnCard[]; check: CompletionCheck }>({
    queue: initialCards,
    check: initialCards.length === 0 ? "confirmed" : "idle",
  });
  const [pendingSwipes, setPendingSwipes] = useState(0);
  const [completionCheckError, setCompletionCheckError] = useState<string | null>(null);
  const generationRef = useRef(0);
  const sentGenerationRef = useRef<number | null>(null);
  const status = learnQueueStatus(queue.length, check);

  const [completedCount, setCompletedCount] = useState(0);
  const [localError, setLocalError] = useState<string | null>(null);
  const [failedSwipe, setFailedSwipe] = useState<{
    card: LearnCard;
    rating: Rating;
    learnDay: string;
  } | null>(null);
  const [handleSwipe, { error }] = useMutation(HandleSwipeMutation);
  const backendError = useMemo(() => getBackendErrorBanner(error), [error]);

  const retryCompletionCheck = useCallback(() => {
    if (status !== "check-failed") return;
    generationRef.current++;
    setCompletionCheckError(null);
    setSession((current) => ({ ...current, check: "idle" }));
  }, [status]);

  // Only an empty server-rendered queue starts complete. When the queue drains,
  // wait for all saves and confirm with a fresh read, even if a background
  // prefetch is still pending or previously found nothing.
  //
  // Contract:
  // - The optimistic `setSession` in `onSwipe` is the sole queue-advance step;
  //   the `handleSwipe` mutation response does NOT modify the queue.
  // - When `queue.length` drops to PREFETCH_THRESHOLD or below (but is
  //   non-zero), a side-channel `client.query`
  //   fetches the next batch of FSRS-scheduled cards and merges them onto the
  //   tail by id, deduplicating against what is already in the queue.
  // - The effect re-fires on every `queue.length` change, so each optimistic
  //   delete naturally re-evaluates whether another prefetch is needed.
  //
  // - fetchPolicy: "network-only" prevents stale data from the Apollo cache.
  // - prefetchInFlightRef guards against double-firing while the previous
  //   request is still pending. Reset in `finally` so a failed attempt does
  //   not block the next threshold crossing.
  // - Failures are silent (console.warn only) so learning can continue on the
  //   current queue. The warn payload omits err.message — backend messages
  //   may carry user-authored content. See
  //   docs/frontend/rsc-error-handling/redact-err-message-from-console-payloads.md.
  // - isMountedRef guards against calling `setSession` on an unmounted component
  //   when a prefetch resolves after unmount. The cleanup sets it to false; the
  //   setup sets it back to true so React 18 StrictMode double-mount works correctly.
  const isMountedRef = useRef(true);
  useEffect(() => {
    isMountedRef.current = true;
    return () => {
      isMountedRef.current = false;
    };
  }, []);

  const prefetchInFlightRef = useRef(false);
  // Ids of every card swiped in this session, scoped to the cardgroup and to the
  // JST learn day tracked by `learnDayRef`. `mergePrefetchedCards` filters each
  // prefetched batch against this set; the reasoning for why an already-swiped
  // card can come back from the server at all, and why the ids stay in the set
  // for a whole learn day rather than being pruned one by one, lives with the
  // policy in `./learn-queue`.
  //
  // A transport failure keeps its id here too, which is harmless: the catch
  // handler puts the card back at the queue head, so the queue itself covers it
  // for as long as it is queued and the learner can re-swipe it.
  const swipedThisSessionRef = useRef<Set<string>>(new Set());
  // The exhaustion verdict returned by the last resolved merge: the due pool
  // added nothing, so every subsequent tail swipe would otherwise fire a
  // redundant network-only query that returns nothing new. The effect
  // short-circuits while this is set.
  //
  // Cleared after a swipe mutation succeeds, on cardgroup change, and at the JST
  // learn-day rollover (which refills the due pool wholesale). The reset is
  // not about the just-swiped card — that one can never come back today — but
  // about the verdict's age: it is a point-in-time snapshot. The review window
  // admits every card due before the JST day end and its eligibility set moves
  // at the 09:00 JST credit rollover; the new-card window grows whenever cards
  // are added, so the pool can refill while the session runs.
  const exhaustedRef = useRef(false);
  // Tracks the cardgroup the exhaustion verdict belongs to. When the active
  // cardgroup changes, the prefetch effect below clears `exhaustedRef` before
  // its threshold checks, because a different deck has its own due pool and a
  // previous "nothing due" verdict must not carry over.
  const exhaustedForCardgroupRef = useRef(cardgroupId);
  // Tracks the JST learn day both session guards belong to. The server rolls the
  // learn day over at JST midnight and re-serves the previous day's cards, so a
  // session that outlives the boundary must drop the swiped-id set (or every
  // re-served card is filtered out) and the exhaustion verdict (or the refilled
  // queue is never fetched). The key is re-read at the start of every swipe and
  // on each run of the prefetch effect below.
  const learnDayRef = useRef(learnDayKey());

  // Drops both session guards when the JST learn day has advanced since they
  // were last keyed. This runs at the top of `onSwipe` as well as inside the
  // prefetch effect: an effect-only check would fire for the first time on the
  // commit caused by the boundary-crossing swipe, which has already recorded its
  // own id, and would therefore erase exactly the guard that stops the racing
  // prefetch from re-appending that card. Resetting before the id is recorded
  // re-registers it into the fresh set, while ids swiped on the previous learn
  // day are still dropped.
  const syncLearnDay = useCallback(() => {
    const today = learnDayKey();
    if (learnDayRef.current === today) return;
    learnDayRef.current = today;
    exhaustedRef.current = false;
    swipedThisSessionRef.current = new Set();
  }, []);

  useEffect(() => {
    if (exhaustedForCardgroupRef.current !== cardgroupId) {
      exhaustedForCardgroupRef.current = cardgroupId;
      exhaustedRef.current = false;
      swipedThisSessionRef.current = new Set();
    }
    syncLearnDay();
    if (queue.length === 0 || queue.length > PREFETCH_THRESHOLD) return;
    if (prefetchInFlightRef.current) return;
    if (exhaustedRef.current) return;
    prefetchInFlightRef.current = true;
    client
      .query({
        query: LearnNextDueCardsDocument,
        variables: { cardgroupId, limit: LEARN_PAGE_LIMIT },
        fetchPolicy: "network-only",
      })
      .then((result) => {
        if (!isMountedRef.current) return;
        const incoming = result.data?.learnNextDueCards ?? [];
        // The merge runs inside the updater so it always sees the freshest
        // queue: `onSwipe`'s optimistic delete can land between this request
        // being issued and its response arriving. Writing `exhaustedRef` here
        // is idempotent, so Strict Mode's double-invoke of the updater is
        // harmless. All queue policy lives in `mergePrefetchedCards`.
        setSession((current) => {
          const merged = mergePrefetchedCards(
            current.queue,
            incoming,
            { dayKey: learnDayRef.current, ids: swipedThisSessionRef.current },
            learnDayRef.current,
          );
          exhaustedRef.current = merged.exhausted;
          return { ...current, queue: merged.queue };
        });
      })
      .catch((err) => {
        // err.message is omitted — backend messages may echo user-authored content.
        // See docs/frontend/rsc-error-handling/redact-err-message-from-console-payloads.md.
        console.warn("[learn] prefetch failed", {
          cardgroupId,
          name: err instanceof Error ? err.name : "unknown",
        });
      })
      .finally(() => {
        prefetchInFlightRef.current = false;
      });
  }, [queue.length, cardgroupId, client, syncLearnDay]);

  useEffect(() => {
    if (queue.length !== 0 || pendingSwipes !== 0 || check !== "idle") return;
    const generation = generationRef.current;
    if (sentGenerationRef.current === generation) return;
    sentGenerationRef.current = generation;

    client
      .query({
        query: LearnNextDueCardsDocument,
        variables: { cardgroupId, limit: LEARN_PAGE_LIMIT },
        fetchPolicy: "network-only",
        // A prefetch may have started before the last save or may never settle.
        context: { queryDeduplication: false },
      })
      .then(({ data }) => {
        if (!isMountedRef.current) return;
        syncLearnDay();
        const dayKey = learnDayRef.current;
        const incoming = data?.learnNextDueCards ?? [];
        setSession((current) => {
          const merged = mergePrefetchedCards(
            current.queue,
            incoming,
            { dayKey, ids: swipedThisSessionRef.current },
            dayKey,
          );
          // A late response can still supply cards, but only the latest check
          // can finish the session.
          return {
            queue: merged.queue,
            check:
              generation === generationRef.current && merged.exhausted
                ? "confirmed"
                : current.check,
          };
        });
      })
      .catch((err) => {
        if (!isMountedRef.current || generation !== generationRef.current) return;
        console.warn("[learn] completion check failed", {
          cardgroupId,
          name: err instanceof Error ? err.name : "unknown",
        });
        setCompletionCheckError(getBackendErrorBanner(err) ?? null);
        setSession((current) => ({ ...current, check: "failed" }));
      });
  }, [queue.length, pendingSwipes, check, cardgroupId, client, syncLearnDay]);

  /**
   * Applies the optimistic queue advance and fires the swipe mutation. Split from
   * `onSwipe` so a failed swipe can be re-submitted with the rating the user
   * originally chose instead of deriving a fresh rating from another gesture.
   */
  const applySwipe = useCallback(
    async (card: LearnCard, rating: Rating) => {
      setPendingSwipes((count) => count + 1);
      generationRef.current++;
      setCompletionCheckError(null);
      setLocalError(null);
      setFailedSwipe(null);
      // Record the card as swiped BEFORE the optimistic removal so the prefetch
      // effect (which the removal can re-fire) filters it out of any racing
      // LearnNextDueCards batch. Recording at swipe time rather than on success
      // also closes the gap between the mutation settling and its continuation
      // running. The id stays in the set until the JST learn day rolls over —
      // see the ref's declaration above. The rollover check runs FIRST so a
      // swipe that crosses JST midnight records its id into the freshly-cleared
      // set, instead of having it erased by the effect this very swipe re-fires.
      syncLearnDay();
      const learnDay = learnDayRef.current;
      swipedThisSessionRef.current.add(card.id);
      setSession((current) => ({
        check: "idle",
        queue: current.queue.filter((candidate) => candidate.id !== card.id),
      }));
      setCompletedCount((current) => current + 1);

      const result = await handleSwipe({
        variables: { input: { cardId: card.id, cardgroupId, rating } },
        // optimisticResponse intentionally omitted — handleSwipe can return InputValidationError
        // and Apollo v3 does not reliably roll back optimistic writes on typed GraphQL errors.
        // See .claude/rules/pagination.md § "Drop `optimisticResponse` for mutations that can
        // fail with typed GraphQL errors". The optimistic queue advance above (via setSession)
        // is React state and is unaffected.
      }).catch((err) => {
        // err.message is omitted — backend messages may echo user-authored content.
        // See docs/frontend/rsc-error-handling/substring-matching-sdk-error-strings.md.
        console.error("[LearnClient] handleSwipe rejected", {
          cardId: card.id,
          cardgroupId,
          name: err instanceof Error ? err.name : "unknown",
        });
        if (!isMountedRef.current) return null;
        setSession((current) => ({
          ...current,
          queue: [card, ...current.queue.filter((candidate) => candidate.id !== card.id)],
        }));
        setCompletedCount((current) => Math.max(0, current - 1));
        setLocalError(swipeSaveFailedMessage);
        setFailedSwipe({ card, rating, learnDay });
        return null;
      });

      // The rejection handler has already restored the card before this decrement.
      if (isMountedRef.current) {
        setPendingSwipes((count) => count - 1);
      }
      if (!result) return;

      // HandleSwipeSuccess needs no payload handling: the optimistic delete
      // already advanced the queue, and the success variant carries only the
      // echoed card id. Only the non-success branches need handling.
      const payload = result.data?.handleSwipe;
      if (payload?.__typename === "HandleSwipeSuccess") {
        // Re-open prefetching in case the pool was previously marked exhausted.
        // That verdict may predate cards that have since become eligible
        // (credit-bound rollover or newly added cards); the just-swiped card
        // itself never returns today.
        exhaustedRef.current = false;
        return;
      }

      if (payload?.__typename === "InputValidationError") {
        // Server rejected the swipe (stale card, cardgroup mismatch, invalid rating).
        // The optimistic queue advanced so learning continues, but we surface to
        // operator telemetry — repeated firing indicates a stale prefetch.
        // payload.message is omitted — it may echo user-authored card content.
        // See docs/frontend/rsc-error-handling/redact-err-message-from-console-payloads.md.
        console.warn("[LearnClient] handleSwipe InputValidationError", {
          cardId: card.id,
          cardgroupId,
          field: payload.field,
        });
        return;
      }

      // Unknown variant or null/undefined payload — optimistic queue is now source of truth.
      // Cast through unknown because TypeScript narrows this branch to `never` once all
      // discriminated union members are handled above.
      const unknownPayload = payload as unknown as { __typename?: string } | null | undefined;
      console.warn("[LearnClient] handleSwipe unexpected payload", {
        typename: unknownPayload?.__typename ?? null,
        cardId: card.id,
        cardgroupId,
      });
    },
    [cardgroupId, handleSwipe, syncLearnDay, swipeSaveFailedMessage],
  );

  const retrySwipe = useCallback(() => {
    if (!failedSwipe) return;
    if (learnDayKey() === failedSwipe.learnDay) {
      void applySwipe(failedSwipe.card, failedSwipe.rating);
      return;
    }
    setFailedSwipe(null);
    setLocalError(tRetry("expired"));
  }, [applySwipe, failedSwipe, tRetry]);

  const onSwipe = useCallback(
    (card: LearnCard, direction: SwipeDirection) =>
      applySwipe(card, ratingFromDirection(direction)),
    [applySwipe],
  );

  return {
    queue,
    status,
    completionCheckError,
    retryCompletionCheck,
    completedCount,
    errorMessage: localError ?? backendError ?? null,
    retryFailedSwipe: failedSwipe ? retrySwipe : null,
    onSwipe,
  };
}
