import { describe, expect, it } from "vitest";
import { assertBoundedTextLaw } from "@/test/text-arbitraries";
import { cardgroupSchema } from "./cardgroup";

describe("cardgroupSchema", () => {
  it("accepts 1..100 graphemes after Go TrimSpace and outputs the trimmed name (property)", () => {
    assertBoundedTextLaw(
      (name) => cardgroupSchema.safeParse({ name }),
      (d: { name: string }) => d.name,
      { max: 100, required: "name is required", tooLong: "name must be at most 100 characters" },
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
