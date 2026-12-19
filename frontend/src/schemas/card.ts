import { z } from "zod";
import { trimLikeGo } from "./go-text";
import { graphemeCount } from "./grapheme";
import { CARD_TEXT_MAX } from "./limits";

// Mirrors NewCardInput / UpdateCardInput in schema/schema.graphql.
const cardSideSchema = (fieldName: string) =>
  z
    .string()
    .overwrite(trimLikeGo)
    .refine((s) => graphemeCount(s) >= 1, { message: `${fieldName} is required` })
    .refine((s) => graphemeCount(s) <= CARD_TEXT_MAX, {
      message: `${fieldName} must be at most ${CARD_TEXT_MAX} characters`,
    });

// Both front and back are required in the form even for updates;
// the form always re-submits both fields for simplicity.
export const cardSchema = z.object({
  front: cardSideSchema("front"),
  back: cardSideSchema("back"),
});
