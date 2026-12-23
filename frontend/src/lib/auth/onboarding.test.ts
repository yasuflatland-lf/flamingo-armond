import fc from "fast-check";
import { describe, expect, it } from "vitest";
import { DISPLAY_NAME_MAX } from "@/schemas/limits";
import { paddedText } from "@/test/text-arbitraries";
import { isUserOnboarded } from "./onboarding";

describe("isUserOnboarded", () => {
  it("is true exactly when the display name has content after Go TrimSpace (property)", () => {
    fc.assert(
      fc.property(paddedText(DISPLAY_NAME_MAX), ({ raw, graphemes }) => {
        expect(isUserOnboarded({ displayName: raw })).toBe(graphemes > 0);
      }),
      { examples: [[{ raw: "", trimmed: "", graphemes: 0 }]] },
    );
  });

  it("returns false when displayName is null", () => {
    expect(isUserOnboarded({ displayName: null })).toBe(false);
  });

  it("returns false when displayName is undefined", () => {
    expect(isUserOnboarded({ displayName: undefined })).toBe(false);
  });

  it("returns true when displayName is only U+FEFF, which a stored name may hold", () => {
    expect(isUserOnboarded({ displayName: "\uFEFF" })).toBe(true);
  });

  it("returns false when me is null", () => {
    expect(isUserOnboarded(null)).toBe(false);
  });

  it("returns false when me is undefined", () => {
    expect(isUserOnboarded(undefined)).toBe(false);
  });
});
