/** Outcome of a card mutation attempt. */
export type CardMutationOutcome =
  | { status: "success" }
  | { status: "validation"; field: string; message: string }
  | { status: "unexpected" }
  | { status: "rejected"; error: unknown };

export type CreateCardOutcome = CardMutationOutcome;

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
