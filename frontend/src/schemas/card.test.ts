import { describe, it } from "vitest";
import { assertBoundedTextLaw, assertTextRejectionLaw } from "@/test/text-arbitraries";
import { cardSchema } from "./card";
import { fieldIssue } from "./field-issue";
import { CARD_TEXT_MAX } from "./limits";

const SIDE = { max: CARD_TEXT_MAX, required: true } as const;

describe("cardSchema", () => {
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

  it.each(["front", "back"] as const)(
    "%s: rejects invisible-only and unstorable text (property)",
    (side) => {
      assertTextRejectionLaw(
        (raw) => cardSchema.safeParse({ front: "a", back: "a", [side]: raw }),
        { required: fieldIssue("required"), unstorable: fieldIssue("unsavable") },
      );
    },
  );
});
