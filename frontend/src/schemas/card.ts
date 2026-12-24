import { z } from "zod";
import { fieldIssue } from "./field-issue";
import { hasVisibleText, isStorableText, trimLikeGo } from "./go-text";
import { graphemeCount } from "./grapheme";
import { CARD_TEXT_MAX } from "./limits";

const cardSideSchema = z
  .string()
  .overwrite(trimLikeGo)
  .refine(hasVisibleText, { message: fieldIssue("required") })
  .refine(isStorableText, { message: fieldIssue("unsavable") })
  .refine((s) => graphemeCount(s) <= CARD_TEXT_MAX, {
    message: fieldIssue("tooLong", { max: CARD_TEXT_MAX }),
  });

export const cardSchema = z.object({
  front: cardSideSchema,
  back: cardSideSchema,
});
