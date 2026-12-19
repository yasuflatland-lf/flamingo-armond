import { describe, expect, it } from "vitest";
import { assertBoundedTextLaw } from "@/test/text-arbitraries";
import { cardgroupSchema } from "./cardgroup";
import { CARDGROUP_NAME_MAX } from "./limits";

describe("cardgroupSchema", () => {
  it(`accepts 1..${CARDGROUP_NAME_MAX} graphemes after Go TrimSpace and outputs the trimmed name (property)`, () => {
    assertBoundedTextLaw(
      (name) => cardgroupSchema.safeParse({ name }),
      (d: { name: string }) => d.name,
      {
        max: CARDGROUP_NAME_MAX,
        required: "name is required",
        tooLong: `name must be at most ${CARDGROUP_NAME_MAX} characters`,
      },
    );
  });

  it("rejects a name of only U+0085", () => {
    const result = cardgroupSchema.safeParse({ name: "\u0085" });
    expect(result.success).toBe(false);
    if (!result.success) {
      expect(result.error.issues.map((i) => i.message)).toContain("name is required");
    }
  });

  it("accepts a name of only U+FEFF", () => {
    const result = cardgroupSchema.safeParse({ name: "\uFEFF" });
    expect(result.success).toBe(true);
    if (result.success) expect(result.data.name).toBe("\uFEFF");
  });
});
