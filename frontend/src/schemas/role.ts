import { z } from "zod";
import { fieldIssue } from "./field-issue";
import { toLowerLikeGo, trimLikeGo } from "./go-text";
import { graphemeCount } from "./grapheme";
import { ROLE_NAME_MAX } from "./limits";

// For allowed ASCII characters, grapheme counts match the server's byte counts.
const roleNameSchema = z
  .string()
  .transform(trimLikeGo)
  .refine((s) => graphemeCount(s) >= 1, { message: fieldIssue("required") })
  .refine((s) => graphemeCount(s) <= ROLE_NAME_MAX, {
    message: fieldIssue("tooLong", { max: ROLE_NAME_MAX }),
  })
  .refine((s) => /^[A-Za-z0-9_-]+$/.test(s), {
    message: fieldIssue("roleNameChars"),
  })
  .transform(toLowerLikeGo);

// The server applies ParseRoleName to both creation and updates.
export const roleSchema = z.object({
  name: roleNameSchema,
});
