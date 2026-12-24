import { useApolloClient, useMutation } from "@apollo/client/react";
import { useTranslations } from "next-intl";
import { useCallback, useEffect, useRef, useState } from "react";
import {
  RATING_META,
  SWIPE_RATING,
  type SwipeDirection,
} from "@/app/learn/[cardgroupId]/_components/types";
import { learnDayKey } from "@/features/learn/learn-day";
import type { HandleSwipeInput, LearnNextDueCardsQuery } from "@/generated/graphql";
import { classifyMutationAuthError, classifyQueryError } from "@/lib/apollo/errors";
import { useBackendErrorText } from "@/lib/apollo/use-backend-error-text";
import { FLAMINGO_EVENT, subscribeFlamingo } from "@/lib/events/flamingo-events";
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
const PREFETCH_THRESHOLD = 5;

function ratingFromDirection(direction: SwipeDirection): Rating {
  return SWIPE_RATING[RATING_META[direction].tone];
}

type SwipeFailure =
  | { kind: "session-expired" }
  | { kind: "save-failed"; retry: () => void }
  | { kind: "retry-expired" };

type CompletionCheckFailure = { kind: "session-expired" } | { kind: "other"; message: string };

export interface UseLearnQueueInput {
  cardgroupId: string;
  initialCards: LearnCard[];
  onRatingNotCounted: () => void;
}

export interface LearnQueue {
  status: LearnQueueStatus;
  completionCheckFailure: CompletionCheckFailure | null;
  retryCompletionCheck: () => void;
  queue: LearnCard[];
  swipeFailure: SwipeFailure | null;
  onSwipe: (card: LearnCard, direction: SwipeDirection) => Promise<void>;
}

export function useLearnQueue({
  cardgroupId,
  initialCards,
  onRatingNotCounted,
}: UseLearnQueueInput): LearnQueue {
  const { bannerOf } = useBackendErrorText();
  const tCommon = useTranslations("Common");
  const client = useApolloClient();
  const [recheckNonce, setRecheckNonce] = useState(0);
  const [{ queue, check }, setSession] = useState<{ queue: LearnCard[]; check: CompletionCheck }>({
    queue: initialCards,
    check: initialCards.length === 0 ? "confirmed" : "idle",
  });
  const [pendingSwipes, setPendingSwipes] = useState(0);
  const [completionCheckFailure, setCompletionCheckFailure] =
    useState<CompletionCheckFailure | null>(null);
  const generationRef = useRef(0);
  const sentGenerationRef = useRef<number | null>(null);
  const status = learnQueueStatus(queue.length, check);

  const [swipeFailure, setSwipeFailure] = useState<SwipeFailure | null>(null);
  const [handleSwipe] = useMutation(HandleSwipeMutation);
  const onRatingNotCountedRef = useRef(onRatingNotCounted);
  useEffect(() => {
    onRatingNotCountedRef.current = onRatingNotCounted;
  }, [onRatingNotCounted]);

  useEffect(() => {
    return subscribeFlamingo(FLAMINGO_EVENT.cardAdded, (detail) => {
      if (detail?.cardgroupId !== cardgroupId) return;
      generationRef.current++;
      setCompletionCheckFailure(null);
      setSession((current) => ({ ...current, check: "idle" }));
      setRecheckNonce((nonce) => nonce + 1);
    });
  }, [cardgroupId]);

  const retryCompletionCheck = useCallback(() => {
    if (status !== "check-failed") return;
    generationRef.current++;
    setCompletionCheckFailure(null);
    setSession((current) => ({ ...current, check: "idle" }));
  }, [status]);

  // React 18 Strict Mode runs effect setup again after cleanup.
  const isMountedRef = useRef(true);
  useEffect(() => {
    isMountedRef.current = true;
    return () => {
      isMountedRef.current = false;
    };
  }, []);

  const prefetchInFlightRef = useRef(false);
  // Keeping a failed swipe ID is safe because the card returns to the queue for retry.
  const swipedThisSessionRef = useRef<Set<string>>(new Set());
  // An empty pool would trigger redundant requests on every remaining swipe.
  // Exhaustion is temporary because new cards and newly eligible reviews can refill the pool.
  // Reviews must be due before the next learning day (00:00 UTC) and last reviewed before the current one.
  const exhaustedRef = useRef(false);
  const exhaustedForCardgroupRef = useRef(cardgroupId);
  // The server can serve swiped cards again on the next learning day (00:00 UTC).
  const learnDayRef = useRef(learnDayKey());

  // Resetting only in the effect would erase the first swipe ID after midnight, letting a racing prefetch restore that card.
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
    const requestedOn = learnDayRef.current;
    prefetchInFlightRef.current = true;
    client
      .query({
        query: LearnNextDueCardsDocument,
        variables: { cardgroupId, limit: LEARN_PAGE_LIMIT },
        fetchPolicy: "network-only",
      })
      .then((result) => {
        if (!isMountedRef.current) return;
        syncLearnDay();
        if (learnDayRef.current !== requestedOn) return;
        const incoming = result.data?.learnNextDueCards ?? [];
        // A swipe can remove a card while the request is pending.
        // The exhaustion write is idempotent under Strict Mode’s double invocation.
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
        // Prefetch failures must not interrupt learning. Backend messages may contain user input.
        console.warn("[learn] prefetch failed", {
          cardgroupId,
          name: err instanceof Error ? err.name : "unknown",
        });
      })
      .finally(() => {
        prefetchInFlightRef.current = false;
      });
  }, [queue.length, cardgroupId, client, syncLearnDay]);

  // biome-ignore lint/correctness/useExhaustiveDependencies: recheckNonce restarts an in-flight check while check stays idle.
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
        setCompletionCheckFailure(
          classifyQueryError(err)?.kind === "unauthenticated"
            ? { kind: "session-expired" }
            : {
                kind: "other",
                message:
                  bannerOf(err, tCommon("somethingWentWrong")) ?? tCommon("somethingWentWrong"),
              },
        );
        setSession((current) => ({ ...current, check: "failed" }));
      });
  }, [
    queue.length,
    pendingSwipes,
    check,
    recheckNonce,
    cardgroupId,
    client,
    syncLearnDay,
    bannerOf,
    tCommon,
  ]);

  // Retries need the original rating without another gesture.
  const applySwipe = useCallback(
    async function applySwipe(card: LearnCard, rating: Rating) {
      setPendingSwipes((count) => count + 1);
      generationRef.current++;
      setCompletionCheckFailure(null);
      setSwipeFailure(null);
      // Optimistic removal can trigger a prefetch before the mutation continuation runs.
      syncLearnDay();
      const learnDay = learnDayRef.current;
      swipedThisSessionRef.current.add(card.id);
      setSession((current) => ({
        check: "idle",
        queue: current.queue.filter((candidate) => candidate.id !== card.id),
      }));

      const result = await handleSwipe({
        variables: { input: { cardId: card.id, cardgroupId, rating } },
        // Apollo v3 can fail to roll back optimistic writes on typed errors such as InputValidationError.
      }).catch((err) => {
        // Backend messages may contain user input.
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
        if (classifyMutationAuthError(err) === "unauthenticated") {
          setSwipeFailure({ kind: "session-expired" });
        } else {
          setSwipeFailure({
            kind: "save-failed",
            retry: () => {
              if (learnDayKey() !== learnDay) {
                setSwipeFailure({ kind: "retry-expired" });
                return;
              }
              void applySwipe(card, rating);
            },
          });
        }
        return null;
      });

      if (isMountedRef.current) {
        setPendingSwipes((count) => count - 1);
      }
      if (!result) return;

      const payload = result.data?.handleSwipe;
      if (payload?.__typename === "HandleSwipeSuccess") {
        if (!payload.counted) {
          swipedThisSessionRef.current.delete(card.id);
          if (isMountedRef.current) onRatingNotCountedRef.current();
        }
        // Other cards may have become eligible since the last prefetch.
        exhaustedRef.current = false;
        return;
      }

      if (payload?.__typename === "InputValidationError") {
        // Repeated rejections indicate a stale prefetch. Messages may contain user-authored card content.
        console.warn("[LearnClient] handleSwipe InputValidationError", {
          cardId: card.id,
          cardgroupId,
          field: payload.field,
        });
        return;
      }

      // TypeScript narrows the payload to never after all known variants are handled.
      const unknownPayload = payload as unknown as { __typename?: string } | null | undefined;
      console.warn("[LearnClient] handleSwipe unexpected payload", {
        typename: unknownPayload?.__typename ?? null,
        cardId: card.id,
        cardgroupId,
      });
    },
    [cardgroupId, handleSwipe, syncLearnDay],
  );

  const onSwipe = useCallback(
    (card: LearnCard, direction: SwipeDirection) =>
      applySwipe(card, ratingFromDirection(direction)),
    [applySwipe],
  );

  return {
    queue,
    status,
    completionCheckFailure,
    retryCompletionCheck,
    swipeFailure,
    onSwipe,
  };
}
