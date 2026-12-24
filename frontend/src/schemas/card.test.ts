import { describe, expect, it } from "vitest";
import { assertBoundedTextLaw } from "@/test/text-arbitraries";
import { cardSchema } from "./card";
import { fieldIssue } from "./field-issue";
import { CARD_TEXT_MAX } from "./limits";

const SIDE = { max: CARD_TEXT_MAX, required: true } as const;

describe("cardSchema", () => {
  it("rejects an invisible back", () => {
    const result = cardSchema.safeParse({ front: "q", back: "\u200B" });
    expect(result.error?.issues.map((issue) => issue.message)).toContain(fieldIssue("required"));
  });

  it(`front: accepts 1..${CARD_TEXT_MAX} graphemes after Go TrimSpace and outputs the trimmed text (property)`, () => {
    assertBoundedTextLaw(
      (front) => cardSchema.safeParse({ front, back: "a" }),
      (d: { front: string }) => d.front,
      SIDE,
    );
  });

  it(`back: accepts 1..${CARD_TEXT_MAX} graphemes after Go TrimSpace and outputs the trimmed text (property)`, () => {
    assertBoundedTextLaw(
      (back) => cardSchema.safeParse({ front: "q", back }),
      (d: { back: string }) => d.back,
      SIDE,
    );
  });

  it.each(["front", "back"])("rejects NUL in %s", (side) => {
    const result = cardSchema.safeParse({ front: "q", back: "a", [side]: "a\0b" });
    expect(result.error?.issues.map((issue) => issue.message)).toContain(fieldIssue("unsavable"));
  });

  it("rejects a front of only U+0085", () => {
    const result = cardSchema.safeParse({ front: "\u0085", back: "a" });
    expect(result.success).toBe(false);
    if (!result.success) {
      expect(result.error.issues.map((i) => i.message)).toContain(fieldIssue("required"));
    }
  });
});
