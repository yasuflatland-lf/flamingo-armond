import { z } from "zod";
import { fieldIssue } from "./field-issue";
import { hasVisibleText, isStorableText, trimLikeGo } from "./go-text";
import { graphemeCount } from "./grapheme";
import { CARDGROUP_NAME_MAX } from "./limits";

const cardgroupNameSchema = z
  .string()
  .overwrite(trimLikeGo)
  .refine(hasVisibleText, { message: fieldIssue("required") })
  .refine(isStorableText, { message: fieldIssue("unsavable") })
  .refine((s) => graphemeCount(s) <= CARDGROUP_NAME_MAX, {
    message: fieldIssue("tooLong", { max: CARDGROUP_NAME_MAX }),
  });

export const cardgroupSchema = z.object({ name: cardgroupNameSchema });
