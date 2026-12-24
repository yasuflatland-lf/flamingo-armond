import { describe, expect, it } from "vitest";
import { assertBoundedTextLaw } from "@/test/text-arbitraries";
import { cardgroupSchema } from "./cardgroup";
import { fieldIssue } from "./field-issue";
import { CARDGROUP_NAME_MAX } from "./limits";

describe("cardgroupSchema", () => {
  it("rejects NUL in name", () => {
    const result = cardgroupSchema.safeParse({ name: "a\0b" });
    expect(result.error?.issues.map((issue) => issue.message)).toContain(fieldIssue("unsavable"));
  });

  it(`accepts 1..${CARDGROUP_NAME_MAX} graphemes after Go TrimSpace and outputs the trimmed name (property)`, () => {
    assertBoundedTextLaw(
      (name) => cardgroupSchema.safeParse({ name }),
      (d: { name: string }) => d.name,
      {
        max: CARDGROUP_NAME_MAX,
        required: true,
      },
    );
  });

  it("rejects a name of only U+0085", () => {
    const result = cardgroupSchema.safeParse({ name: "\u0085" });
    expect(result.success).toBe(false);
    if (!result.success) {
      expect(result.error.issues.map((i) => i.message)).toContain(fieldIssue("required"));
    }
  });

  it("requires visible text for a name of only U+FEFF", () => {
    const result = cardgroupSchema.safeParse({ name: "\uFEFF" });
    expect(result.error?.issues.map((issue) => issue.message)).toContain(fieldIssue("required"));
  });
});
