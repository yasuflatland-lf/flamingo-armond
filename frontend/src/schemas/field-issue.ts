import { z } from "zod";

export const FIELD_ISSUE_CODES = [
  "required",
  "tooLong",
  "unsavable",
  "reserved",
  "roleNameChars",
  "sortOrderRange",
] as const;

type FieldIssueCode = (typeof FIELD_ISSUE_CODES)[number];
const issueSchema = z.object({
  code: z.enum(FIELD_ISSUE_CODES),
  min: z.number().optional(),
  max: z.number().optional(),
});
type FieldIssue = z.infer<typeof issueSchema>;

// TanStack Form only preserves the Zod message.
export function fieldIssue(code: FieldIssueCode, values?: { min?: number; max?: number }): string {
  return JSON.stringify({ code, ...values });
}

export function parseFieldIssue(message: string): FieldIssue | null {
  try {
    return issueSchema.safeParse(JSON.parse(message)).data ?? null;
  } catch {
    return null;
  }
}
