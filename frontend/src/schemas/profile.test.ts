import fc from "fast-check";
import { describe, expect, it } from "vitest";
import { assertBoundedTextLaw, boundedTextExamples, paddedText } from "@/test/text-arbitraries";
import { BIO_MAX, DISPLAY_NAME_MAX } from "./limits";
import { updateProfileSchema } from "./profile";

describe("updateProfileSchema", () => {
  it(`displayName: accepts 1..${DISPLAY_NAME_MAX} graphemes after Go TrimSpace and outputs the trimmed name (property)`, () => {
    assertBoundedTextLaw(
      (displayName) => updateProfileSchema.safeParse({ displayName }),
      (d: { displayName: string }) => d.displayName,
      {
        max: DISPLAY_NAME_MAX,
        required: "Display name is required",
        tooLong: `Display name must be ${DISPLAY_NAME_MAX} characters or fewer`,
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
              r.error.issues.some(
                (i) => i.message === `Bio must be ${BIO_MAX} characters or fewer`,
              );
      }),
      { examples: boundedTextExamples(BIO_MAX) },
    );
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

  it("rejects a displayName of only U+0085 (Go TrimSpace strips it)", () => {
    const result = updateProfileSchema.safeParse({ displayName: "\u0085" });
    expect(result.success).toBe(false);
    if (!result.success) {
      expect(result.error.issues.map((i) => i.message)).toContain("Display name is required");
    }
  });

  it("accepts a displayName of only U+FEFF (Go TrimSpace keeps it)", () => {
    const result = updateProfileSchema.safeParse({ displayName: "\uFEFF" });
    expect(result.success).toBe(true);
    if (result.success) expect(result.data.displayName).toBe("\uFEFF");
  });

  it("rejects a reserved displayName (exact)", () => {
    const result = updateProfileSchema.safeParse({ displayName: "admin" });
    expect(result.success).toBe(false);
    if (!result.success) {
      expect(result.error.issues.map((i) => i.message)).toContain("Display name is reserved");
    }
  });

  it("rejects a reserved displayName case-insensitively", () => {
    const result = updateProfileSchema.safeParse({ displayName: "Admin" });
    expect(result.success).toBe(false);
    if (!result.success) {
      expect(result.error.issues.map((i) => i.message)).toContain("Display name is reserved");
    }
  });

  it("rejects a reserved displayName written with U+0130", () => {
    for (const displayName of ["ADM\u0130N", "adm\u0130n"]) {
      const result = updateProfileSchema.safeParse({ displayName });
      expect(result.success).toBe(false);
      if (!result.success) {
        expect(result.error.issues.map((i) => i.message)).toContain("Display name is reserved");
      }
    }
  });

  it("rejects a reserved displayName after trimming surrounding whitespace", () => {
    const result = updateProfileSchema.safeParse({ displayName: "  root  " });
    expect(result.success).toBe(false);
    if (!result.success) {
      expect(result.error.issues.map((i) => i.message)).toContain("Display name is reserved");
    }
  });

  it("rejects the lowercased role-name 'general'", () => {
    const result = updateProfileSchema.safeParse({ displayName: "general" });
    expect(result.success).toBe(false);
  });

  it("accepts a non-reserved name that merely contains a reserved word (no substring match)", () => {
    const result = updateProfileSchema.safeParse({ displayName: "administrator2" });
    expect(result.success).toBe(true);
  });
});
