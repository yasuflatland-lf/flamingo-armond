import { z } from "zod";
import { ADMIN_ROLE_NAME, GENERAL_ROLE_NAME } from "@/lib/auth/roles";
import { toLowerLikeGo, trimLikeGo } from "./go-text";
import { graphemeCount } from "./grapheme";
import { BIO_MAX, DISPLAY_NAME_MAX } from "./limits";

// Mirrors UpdateProfileInput in schema/schema.graphql; bio: undefined = unchanged, "" = explicit clear.
// UAX #29 grapheme cluster counting keeps FE and BE length rules in sync.
// Native JS trimming and lowercasing differ from domain.ParseDisplayName / domain.ParseBio; use ./go-text.

// Advisory mirror of backend/internal/domain/display_name.go `reservedDisplayNames`.
// The backend (`domain.ParseDisplayName`) remains the sole authority; this set only
// gives instant inline feedback so a reserved name need not cost a server round-trip.
// Exact lowercased equality only — no substring matching. Includes the lowercased
// role-name constants ADMIN_ROLE_NAME and GENERAL_ROLE_NAME, mirroring backend
// AdminRoleName and GeneralRoleName.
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
  .refine((s) => graphemeCount(s) >= 1, { message: "Display name is required" })
  .refine((s) => graphemeCount(s) <= DISPLAY_NAME_MAX, {
    message: `Display name must be ${DISPLAY_NAME_MAX} characters or fewer`,
  })
  .refine((s) => !reservedDisplayNames.has(toLowerLikeGo(s)), {
    message: "Display name is reserved",
  });

const bio = z
  .string()
  .optional()
  .refine((s) => s === undefined || graphemeCount(trimLikeGo(s)) <= BIO_MAX, {
    message: `Bio must be ${BIO_MAX} characters or fewer`,
  });

export const updateProfileSchema = z.object({
  displayName,
  bio,
});
