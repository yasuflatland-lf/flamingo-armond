import fc from "fast-check";
import { describe, expect, it } from "vitest";
import { learnDayKey } from "./learn-day";

describe("learnDayKey", () => {
  // Japan observed daylight saving time in 1948-1951, so this range starts in 2000.
  const dates = fc.date({
    min: new Date("2000-01-01T00:00:00.000Z"),
    max: new Date("2100-12-31T23:59:59.999Z"),
    noInvalidDate: true,
  });

  it("matches the Asia/Tokyo calendar date for any instant in 2000-2100 (property)", () => {
    const formatter = new Intl.DateTimeFormat("en-CA", { timeZone: "Asia/Tokyo" });
    fc.assert(fc.property(dates, (date) => learnDayKey(date) === formatter.format(date)));
  });

  it("rolls over exactly at 15:00Z (property)", () => {
    fc.assert(
      fc.property(dates, (date) => {
        const boundary = new Date(
          Date.UTC(date.getUTCFullYear(), date.getUTCMonth(), date.getUTCDate(), 15),
        );
        const previous = new Date(boundary.getTime() - 1);
        const beforeKey = learnDayKey(previous);
        const afterKey = learnDayKey(boundary);
        const previousDay = new Date(`${afterKey}T00:00:00.000Z`);
        previousDay.setUTCDate(previousDay.getUTCDate() - 1);
        return beforeKey !== afterKey && beforeKey === previousDay.toISOString().slice(0, 10);
      }),
    );
  });

  it("defaults to the current system time when called with no argument", () => {
    // Bracket the no-argument call so the assertion holds even if the clock
    // crosses the JST boundary mid-test.
    const before = learnDayKey(new Date());
    const actual = learnDayKey();
    const after = learnDayKey(new Date());
    expect([before, after]).toContain(actual);
  });
});
