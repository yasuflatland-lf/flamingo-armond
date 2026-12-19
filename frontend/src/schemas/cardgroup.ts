import { z } from "zod";
import { trimLikeGo } from "./go-text";
import { graphemeCount } from "./grapheme";
import { CARDGROUP_NAME_MAX } from "./limits";

// Mirrors NewCardgroupInput / UpdateCardgroupInput in schema/schema.graphql.
const cardgroupNameSchema = z
  .string()
  .overwrite(trimLikeGo)
  .refine((s) => graphemeCount(s) >= 1, { message: "name is required" })
  .refine((s) => graphemeCount(s) <= CARDGROUP_NAME_MAX, {
    message: `name must be at most ${CARDGROUP_NAME_MAX} characters`,
  });

export const cardgroupSchema = z.object({ name: cardgroupNameSchema });
