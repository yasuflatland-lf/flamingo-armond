/** @module */

import type { UnexpectedPayload, ValidationFailure } from "@/lib/apollo/mutation-outcome";

export type CardMutationOutcome =
  | { status: "success" }
  | ValidationFailure
  | UnexpectedPayload
  | { status: "rejected"; error: unknown };

export type CreateCardOutcome =
  CardMutationOutcome | { status: "duplicate"; existingCardId: string; existingBack: string };

export type DuplicateCardFront = {
  existingCardId: string;
  existingBack: string;
  attemptedFront: string;
  attemptedBack: string;
};

export interface CardFormValues {
  front: string;
  back: string;
}

export function cardMatchesSearch(
  card: { front: string; back: string },
  searchValue: string,
): boolean {
  const normalized = searchValue.trim().toLowerCase();
  if (normalized === "") return true;
  return (
    card.front.toLowerCase().includes(normalized) || card.back.toLowerCase().includes(normalized)
  );
}
