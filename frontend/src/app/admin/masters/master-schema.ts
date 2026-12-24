import { z } from "zod";
import { fieldIssue } from "@/schemas/field-issue";
import { hasVisibleText, isStorableText, trimLikeGo } from "@/schemas/go-text";
import { graphemeCount } from "@/schemas/grapheme";
import { CARDGROUP_NAME_MAX, DESCRIPTION_MAX } from "@/schemas/limits";

// TanStack Form requires a Standard Schema with string input for this field.
export const masterNameSchema = z
  .string()
  .transform(trimLikeGo)
  .refine(hasVisibleText, { message: fieldIssue("required") })
  .refine(isStorableText, { message: fieldIssue("unsavable") })
  .refine((s) => graphemeCount(s) <= CARDGROUP_NAME_MAX, {
    message: fieldIssue("tooLong", { max: CARDGROUP_NAME_MAX }),
  });

export const masterDescriptionSchema = z
  .string()
  .transform(trimLikeGo)
  .refine(isStorableText, { message: fieldIssue("unsavable") })
  .refine((s) => graphemeCount(s) <= DESCRIPTION_MAX, {
    message: fieldIssue("tooLong", { max: DESCRIPTION_MAX }),
  });

// Number() also accepts hexadecimal, scientific notation and leading plus signs.
// PostgreSQL integer is 32-bit, but Go accepts 64-bit values that can cause server errors.
const SORT_ORDER_MIN = -2147483648;
const SORT_ORDER_MAX = 2147483647;

export const masterSortOrderSchema = z.string().refine(
  (s) => {
    const trimmed = trimLikeGo(s);
    if (trimmed === "") return true;
    if (!/^-?\d+$/.test(trimmed)) return false;
    const n = Number(trimmed);
    return n >= SORT_ORDER_MIN && n <= SORT_ORDER_MAX;
  },
  { message: fieldIssue("sortOrderRange", { min: SORT_ORDER_MIN, max: SORT_ORDER_MAX }) },
);
