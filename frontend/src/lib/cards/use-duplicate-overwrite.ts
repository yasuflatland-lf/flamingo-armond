"use client";

import { useCallback, useRef, useState } from "react";
import { getBackendFieldErrors } from "@/lib/apollo/errors";
import { useBackendErrorText } from "@/lib/apollo/use-backend-error-text";
import type { CardMutationOutcome, DuplicateCardFront } from "./card-mutation-outcomes";

type UseDuplicateOverwriteInput = {
  overwriteBack: (cardId: string, back: string) => Promise<CardMutationOutcome>;
  onOverwritten: () => void;
  overwriteFailedMessage: string;
};

export function useDuplicateOverwrite({
  overwriteBack,
  onOverwritten,
  overwriteFailedMessage,
}: UseDuplicateOverwriteInput) {
  const { bannerOf } = useBackendErrorText();
  const [duplicate, setDuplicate] = useState<DuplicateCardFront | null>(null);
  const [overwriteError, setOverwriteError] = useState<string | null>(null);
  const [overwriting, setOverwriting] = useState(false);
  const pending = useRef(false);

  const offer = useCallback((next: DuplicateCardFront) => {
    if (pending.current) return;
    setDuplicate(next);
    setOverwriteError(null);
  }, []);

  const cancel = useCallback(() => {
    if (pending.current) return;
    setDuplicate(null);
    setOverwriteError(null);
  }, []);

  const confirm = useCallback(async () => {
    if (!duplicate || pending.current) return;
    pending.current = true;
    setOverwriting(true);
    setOverwriteError(null);

    try {
      const outcome = await overwriteBack(duplicate.existingCardId, duplicate.attemptedBack);
      switch (outcome.status) {
        case "success":
          setDuplicate(null);
          onOverwritten();
          break;
        case "validation":
          setOverwriteError(outcome.message);
          break;
        case "rejected":
          setOverwriteError(
            getBackendFieldErrors(outcome.error).back ??
              bannerOf(outcome.error, overwriteFailedMessage) ??
              overwriteFailedMessage,
          );
          break;
        case "unexpected":
          setOverwriteError(overwriteFailedMessage);
          break;
      }
    } finally {
      pending.current = false;
      setOverwriting(false);
    }
  }, [bannerOf, duplicate, onOverwritten, overwriteBack, overwriteFailedMessage]);

  return { duplicate, offer, confirm, cancel, overwriting, overwriteError };
}
