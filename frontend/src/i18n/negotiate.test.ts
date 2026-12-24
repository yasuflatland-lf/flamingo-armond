import { describe, expect, it } from "vitest";
import { resolveLocale } from "./negotiate";

describe("resolveLocale without a cookie", () => {
  it("returns ja when Japanese is the top preference", () => {
    expect(resolveLocale(null, "ja,en;q=0.8")).toBe("ja");
    expect(resolveLocale(null, "ja-JP,ja;q=0.9,en;q=0.8")).toBe("ja");
  });

  it("returns en when English outranks Japanese", () => {
    expect(resolveLocale(null, "en-US,en;q=0.9,ja;q=0.5")).toBe("en");
    expect(resolveLocale(null, "ja;q=0.5,en;q=0.9")).toBe("en");
  });

  it("demotes tags with malformed q-weights (NaN coerced to 0, then dropped)", () => {
    expect(resolveLocale(null, "ja;q=abc,en;q=0.5")).toBe("en");
    expect(resolveLocale(null, "ja;q=,en;q=0.9")).toBe("en");
  });

  it("drops tags explicitly rejected with q=0 (RFC 7231)", () => {
    expect(resolveLocale(null, "ja;q=0,en;q=0.1")).toBe("en");
    expect(resolveLocale(null, "ja;q=0")).toBe("en");
  });

  it("breaks q-ties by source order (stable sort)", () => {
    expect(resolveLocale(null, "ja;q=0.5,en;q=0.5")).toBe("ja");
    expect(resolveLocale(null, "en;q=0.5,ja;q=0.5")).toBe("en");
    expect(resolveLocale(null, "ja,en")).toBe("ja");
  });

  it("falls back to the default for unsupported or missing headers", () => {
    expect(resolveLocale(null, "fr-FR,de;q=0.7")).toBe("en");
    expect(resolveLocale(null, null)).toBe("en");
    expect(resolveLocale(null, "")).toBe("en");
  });
});

describe("resolveLocale", () => {
  it("prefers a valid cookie over Accept-Language", () => {
    expect(resolveLocale("ja", "en-US,en;q=0.9")).toBe("ja");
    expect(resolveLocale("en", "ja")).toBe("en");
  });

  it("falls through to Accept-Language when the cookie is absent or unsupported", () => {
    expect(resolveLocale(undefined, "ja")).toBe("ja");
    expect(resolveLocale(null, "ja")).toBe("ja");
    expect(resolveLocale("fr", "ja")).toBe("ja");
    expect(resolveLocale("", "en")).toBe("en");
  });

  it("accepts whitespace before the q parameter", () => {
    expect(resolveLocale(null, "ja ;q=0.9, en;q=0.1")).toBe("ja");
  });

  it("falls back to the default when neither cookie nor header matches", () => {
    expect(resolveLocale(undefined, undefined)).toBe("en");
    expect(resolveLocale("xx", "fr")).toBe("en");
  });
});
