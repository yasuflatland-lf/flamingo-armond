import fc from "fast-check";
import { describe, expect, it } from "vitest";
import {
  assertBoundedTextLaw,
  assertTextRejectionLaw,
  boundedTextExamples,
  GO_SPACES,
  INVISIBLE_CHARS,
  paddedText,
} from "@/test/text-arbitraries";
import { fieldIssue } from "./field-issue";
import { BIO_MAX, DISPLAY_NAME_MAX } from "./limits";
import { reservedDisplayNames, updateProfileSchema } from "./profile";

describe("updateProfileSchema", () => {
  it("rejects NUL in bio", () => {
    const result = updateProfileSchema.safeParse({ displayName: "Alice", bio: "a\0b" });
    expect(result.error?.issues.map((issue) => issue.message)).toContain(fieldIssue("unsavable"));
  });

  it(`displayName: accepts 1..${DISPLAY_NAME_MAX} graphemes after Go TrimSpace and outputs the trimmed name (property)`, () => {
    assertBoundedTextLaw(
      (displayName) => updateProfileSchema.safeParse({ displayName }),
      (d: { displayName: string }) => d.displayName,
      {
        max: DISPLAY_NAME_MAX,
        required: true,
      },
    );
  });

  it(`bio: accepts iff at most ${BIO_MAX} graphemes after Go TrimSpace and passes the raw value through (property)`, () => {
    fc.assert(
      fc.property(paddedText(BIO_MAX), ({ raw, graphemes }) => {
        const r = updateProfileSchema.safeParse({ displayName: "Alice", bio: raw });
        return graphemes <= BIO_MAX
          ? r.success && r.data.bio === raw
          : !r.success &&
              r.error.issues.some((i) => i.message === fieldIssue("tooLong", { max: BIO_MAX }));
      }),
      { examples: boundedTextExamples(BIO_MAX) },
    );
  });

  it("passes an invisible bio through unchanged", () => {
    expect(updateProfileSchema.parse({ displayName: "Alice", bio: "\u200B" }).bio).toBe("\u200B");
  });

  it("accepts undefined bio", () => {
    const input = { displayName: "Alice" };
    const result = updateProfileSchema.safeParse(input);
    expect(result.success).toBe(true);
    if (result.success) {
      expect(result.data.bio).toBeUndefined();
    }
  });

  it("accepts empty string bio (explicit clear)", () => {
    const input = { displayName: "Alice", bio: "" };
    const result = updateProfileSchema.safeParse(input);
    expect(result.success).toBe(true);
    if (result.success) {
      expect(result.data.bio).toBe("");
    }
  });

  it(`rejects a ${BIO_MAX}-grapheme bio followed by U+FEFF (not trimmed by Go)`, () => {
    const result = updateProfileSchema.safeParse({
      displayName: "Alice",
      bio: `${"x".repeat(BIO_MAX)}\uFEFF`,
    });
    expect(result.success).toBe(false);
  });

  it("displayName: rejects invisible-only and unstorable text (property)", () => {
    assertTextRejectionLaw((displayName) => updateProfileSchema.safeParse({ displayName }), {
      required: fieldIssue("required"),
      unstorable: fieldIssue("unsavable"),
    });
  });

  it("displayName: rejects every reserved word under case, fullwidth, invisible-character and Go-space variants (property)", () => {
    const pad = fc.string({ unit: fc.constantFrom(...GO_SPACES), maxLength: 2 });
    const variant = fc.record({
      upper: fc.boolean(),
      wide: fc.boolean(),
      gap: fc.constantFrom("", ...INVISIBLE_CHARS),
    });
    const reserved = fc.constantFrom(...reservedDisplayNames).chain((word) =>
      fc.array(variant, { minLength: word.length, maxLength: word.length }).map((variants) =>
        variants
          .map(({ upper, wide, gap }, index) => {
            const char = upper ? word.charAt(index).toUpperCase() : word.charAt(index);
            const letter = wide ? String.fromCharCode(char.charCodeAt(0) + 0xfee0) : char;
            return index === word.length - 1 ? letter : letter + gap;
          })
          .join(""),
      ),
    );
    fc.assert(
      fc.property(pad, reserved, pad, (lead, name, trail) => {
        const result = updateProfileSchema.safeParse({ displayName: lead + name + trail });
        return (
          !result.success && result.error.issues.some((i) => i.message === fieldIssue("reserved"))
        );
      }),
    );
  });

  it("rejects a reserved displayName written with U+0130", () => {
    for (const displayName of ["ADM\u0130N", "adm\u0130n"]) {
      const result = updateProfileSchema.safeParse({ displayName });
      expect(result.success).toBe(false);
      if (!result.success) {
        expect(result.error.issues.map((i) => i.message)).toContain(fieldIssue("reserved"));
      }
    }
  });

  it("accepts a non-reserved name that merely contains a reserved word (no substring match)", () => {
    const result = updateProfileSchema.safeParse({ displayName: "administrator2" });
    expect(result.success).toBe(true);
  });
});
