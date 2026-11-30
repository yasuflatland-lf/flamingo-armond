// @vitest-environment node
import fc from "fast-check";
import { describe, expect, it } from "vitest";
import { sanitizeReturnTo } from "./sanitize-return-to";

const ALPHABET = [
  "/",
  "/",
  "/",
  "\\",
  "\t",
  "\n",
  "\r",
  ".",
  ".",
  "%",
  "2",
  "F",
  "e",
  "v",
  "i",
  "l",
  ":",
  "?",
  "#",
  "@",
  " ",
  "a",
  "\u0000",
  "　",
  "h",
  "t",
  "p",
  "s",
  "x",
  "=",
];
const APP_ORIGIN = "https://app.example";

describe("sanitizeReturnTo", () => {
  it("rejects undefined", () => {
    expect(sanitizeReturnTo(undefined)).toBeNull();
  });

  it("rejects empty string", () => {
    expect(sanitizeReturnTo("")).toBeNull();
  });

  it("rejects backslash-bypass /\\\\evil.com", () => {
    // double-escaped to land "/\\evil.com" as the runtime string -- verify the helper
    // when called with the raw form a browser may emit
    expect(sanitizeReturnTo("/\\\\evil.com")).toBeNull();
  });

  it.each([
    ["/\t/evil.com", null],
    ["/\n/evil.com", null],
    ["/\r\\evil.com", null],
    ["//evil.com", null],
    ["/\\evil.com", null],
    ["https://x", null],
    ["/..//evil.com", null],
    ["/.%2e//evil.com", null],
    ["/ok?x=1#h", "/ok?x=1#h"],
    ["/", "/"],
    ["/cards new", "/cards%20new"],
  ])("sanitizeReturnTo(%j) returns %j", (input, expected) => {
    expect(sanitizeReturnTo(input)).toBe(expected);
  });

  it.each([
    ["evil.com"],
    ["?x=1"],
    ["#h"],
    ["a/b"],
    ["//["],
    ["javascript:alert(1)"],
    ["data:text/html,x"],
    ["http:evil.com"],
    ["//user@evil.com"],
    ["/\t/user:pw@evil.com"],
    ["/\t/ｅvil.com"],
    ["//%65vil.com"],
    ["//internal.invalid:8080/x"],
    ["/.//evil.com"],
    ["/%2e%2e//evil.com"],
    [" //evil.com"],
  ])("rejects %j", (input) => {
    expect(sanitizeReturnTo(input)).toBeNull();
  });

  it.each([
    ["/%2F/evil.com", "/%2F/evil.com"],
    ["/%5Cevil.com", "/%5Cevil.com"],
    ["/@evil.com", "/@evil.com"],
    ["/　/evil.com", "/%E3%80%80/evil.com"],
    ["/a/../learn/abc", "/learn/abc"],
    ["/ok\t", "/ok"],
    // A sentinel-host spoof keeps only its path; the host never reaches the caller.
    ["/\t/internal.invalid/x", "/x"],
  ])("accepts %j as the same-origin path %j", (input, expected) => {
    expect(sanitizeReturnTo(input)).toBe(expected);
  });

  it.each([[["/a", "//evil.com"]], [5], [{}]])("rejects non-string runtime value %j", (value) => {
    expect(sanitizeReturnTo(value as unknown as string)).toBeNull();
  });

  it("accepted values resolve to the app origin and are idempotent", () => {
    fc.assert(
      fc.property(fc.string({ unit: fc.constantFrom(...ALPHABET), maxLength: 12 }), (suffix) => {
        const input = `/${suffix}`;
        const result = sanitizeReturnTo(input);
        if (result === null) return;
        expect(new URL(result, APP_ORIGIN).origin).toBe(APP_ORIGIN);
        expect(result.startsWith("/")).toBe(true);
        expect(sanitizeReturnTo(result)).toBe(result);
      }),
      { numRuns: 5000 },
    );
  });
});
