import { describe, expect, it } from "vitest";
import { formatDateTime, formatMediumDate } from "./format";

describe("formatMediumDate", () => {
  // Midday UTC keeps the calendar date stable across runner time zones.
  const iso = "2026-06-11T12:00:00Z";

  it("formats with the en-US locale (abbreviated month)", () => {
    expect(formatMediumDate(iso, "en-US")).toBe("Jun 11, 2026");
  });

  it("honors a Japanese locale (year-first, distinct from en-US)", () => {
    const ja = formatMediumDate(iso, "ja-JP");
    // Japanese date formatting varies with the runtime's ICU data.
    expect(ja).toMatch(/^2026/);
    expect(ja).not.toBe(formatMediumDate(iso, "en-US"));
  });

  it("defaults to en-US when no locale is passed", () => {
    expect(formatMediumDate(iso)).toMatch(/Jun/);
  });
});

describe("formatDateTime", () => {
  // Midday UTC keeps the calendar date stable across runner time zones.
  const iso = "2026-06-15T12:00:00.000Z";

  it("renders date and time for the en-US locale", () => {
    const out = formatDateTime(iso, "en-US");
    expect(out).toMatch(/^Jun 15, 2026, \d{1,2}:\d{2}\s[AP]M$/);
  });

  it("honors a Japanese locale (year-first, distinct from en-US)", () => {
    const ja = formatDateTime(iso, "ja-JP");
    expect(ja).toMatch(/^2026/);
    expect(ja).not.toBe(formatDateTime(iso, "en-US"));
  });

  it('accepts the app\'s bare locale tags ("ja"), as passed by useLocale()', () => {
    const ja = formatDateTime(iso, "ja");
    expect(ja).toMatch(/^2026/);
    expect(ja).not.toBe(formatDateTime(iso, "en"));
  });

  it("defaults to en-US when no locale is passed", () => {
    expect(formatDateTime(iso)).toMatch(/\d{1,2}:\d{2}/);
  });
});
