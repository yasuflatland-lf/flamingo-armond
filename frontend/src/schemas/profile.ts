import { z } from "zod";
import { ADMIN_ROLE_NAME, GENERAL_ROLE_NAME } from "@/lib/auth/roles";
import { fieldIssue } from "./field-issue";
import { hasVisibleText, isStorableText, reservedNameKey, trimLikeGo } from "./go-text";
import { graphemeCount } from "./grapheme";
import { BIO_MAX, DISPLAY_NAME_MAX } from "./limits";

// UpdateProfileInput distinguishes an omitted bio (unchanged) from an empty string (clear).
// JavaScript trimming and case conversion differ from Go's. Lengths must match Go's UAX #29 counts.

// The backend enforces reserved names. This copy avoids a round trip for inline feedback.
// Role constants must already be in reservedNameKey form.
/** @public */
export const reservedDisplayNames: ReadonlySet<string> = new Set<string>([
  ADMIN_ROLE_NAME,
  "administrator",
  "root",
  "system",
  "support",
  "moderator",
  "mod",
  "staff",
  "official",
  "flamingo",
  "flamingo-armond",
  GENERAL_ROLE_NAME,
]);

const displayName = z
  .string()
  .overwrite(trimLikeGo)
  .refine(hasVisibleText, { message: fieldIssue("required") })
  .refine(isStorableText, { message: fieldIssue("unsavable") })
  .refine((s) => graphemeCount(s) <= DISPLAY_NAME_MAX, {
    message: fieldIssue("tooLong", { max: DISPLAY_NAME_MAX }),
  })
  .refine((s) => !reservedDisplayNames.has(reservedNameKey(s)), {
    message: fieldIssue("reserved"),
  });

const bio = z
  .string()
  .refine(isStorableText, { message: fieldIssue("unsavable") })
  .optional()
  .refine((s) => s === undefined || graphemeCount(trimLikeGo(s)) <= BIO_MAX, {
    message: fieldIssue("tooLong", { max: BIO_MAX }),
  });

export const updateProfileSchema = z.object({
  displayName,
  bio,
});
