/**
 * Shared mutation outcome types and search predicate for the card mutation
 * hooks behind the cards and master-cards screens and the add-card hooks.
 *
 * @module
 */

/**
 * Outcome of a card mutation attempt.
 *
 * - `success` means the mutation completed successfully.
 * - `validation` carries a field and message for inline display.
 * - `unexpected` means the mutation returned an unrecognized payload.
 * - `rejected` carries the rejection reason so callers can surface backend
 *   field errors or error banners.
 */
export type CardMutationOutcome =
  | { status: "success" }
  | { status: "validation"; field: string; message: string }
  | { status: "unexpected" }
  | { status: "rejected"; error: unknown };

/** Outcome of a create attempt, including an existing card that can be overwritten. */
export type CreateCardOutcome =
  | CardMutationOutcome
  | { status: "duplicate"; existingCardId: string; existingBack: string };

export type DuplicateCardFront = {
  existingCardId: string;
  existingBack: string;
  attemptedFront: string;
  attemptedBack: string;
};

/** Form values shared by create and update. */
export interface CardFormValues {
  front: string;
  back: string;
}

/**
 * True when the card's front or back contains the (trimmed, lowercased) search
 * term. An empty search matches everything. Decides whether a freshly-created
 * card should also be written into the active-filter cache entry.
 */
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
