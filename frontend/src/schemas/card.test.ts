import { describe, expect, it } from "vitest";
import { assertBoundedTextLaw } from "@/test/text-arbitraries";
import { cardSchema } from "./card";
import { CARD_TEXT_MAX } from "./limits";

const SIDE = { max: CARD_TEXT_MAX } as const;

describe("cardSchema", () => {
  it(`front: accepts 1..${CARD_TEXT_MAX} graphemes after Go TrimSpace and outputs the trimmed text (property)`, () => {
    assertBoundedTextLaw(
      (front) => cardSchema.safeParse({ front, back: "a" }),
      (d: { front: string }) => d.front,
      {
        ...SIDE,
        required: "front is required",
        tooLong: `front must be at most ${CARD_TEXT_MAX} characters`,
      },
    );
  });

  it(`back: accepts 1..${CARD_TEXT_MAX} graphemes after Go TrimSpace and outputs the trimmed text (property)`, () => {
    assertBoundedTextLaw(
      (back) => cardSchema.safeParse({ front: "q", back }),
      (d: { back: string }) => d.back,
      {
        ...SIDE,
        required: "back is required",
        tooLong: `back must be at most ${CARD_TEXT_MAX} characters`,
      },
    );
  });

  it("rejects a front of only U+0085", () => {
    const result = cardSchema.safeParse({ front: "\u0085", back: "a" });
    expect(result.success).toBe(false);
    if (!result.success) {
      expect(result.error.issues.map((i) => i.message)).toContain("front is required");
    }
  });
});
