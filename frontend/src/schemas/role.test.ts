import fc from "fast-check";
import { describe, it } from "vitest";
import { GO_SPACES } from "@/test/text-arbitraries";
import { fieldIssue } from "./field-issue";
import { ROLE_NAME_MAX } from "./limits";
import { roleSchema } from "./role";

const ALLOWED = Array.from("ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789_-");
const allowedName = (min: number, max: number) =>
  fc.string({ unit: fc.constantFrom(...ALLOWED), minLength: min, maxLength: max });
const pad = fc.string({ unit: fc.constantFrom(...GO_SPACES), maxLength: 2 });
const CHARSET_MESSAGE = fieldIssue("roleNameChars");
const ASCII_PUNCTUATION = Array.from("!\"#$%&'()*+,./:;<=>?@[\\]^`{|}~");
const outside = fc.constantFrom(...ASCII_PUNCTUATION, "\u0130", "\uFEFF", "\0", "\u00E9", "\u3042");

describe("roleSchema", () => {
  it("accepts 1..50 allowed characters after Go TrimSpace and outputs the lowercased name (property)", () => {
    const length = fc.oneof(
      fc.integer({ min: 0, max: 2 }),
      fc.integer({ min: ROLE_NAME_MAX - 2, max: ROLE_NAME_MAX + 2 }),
      fc.integer({ min: 0, max: ROLE_NAME_MAX + 2 }),
    );
    const names = length.chain((n) => allowedName(n, n));
    fc.assert(
      fc.property(pad, names, pad, (lead, name, trail) => {
        const result = roleSchema.safeParse({ name: lead + name + trail });
        const messages = result.success ? [] : result.error.issues.map((i) => i.message);
        if (name.length === 0) return messages.includes(fieldIssue("required"));
        if (name.length > ROLE_NAME_MAX) {
          return messages.includes(fieldIssue("tooLong", { max: ROLE_NAME_MAX }));
        }
        return result.success && result.data.name === name.toLowerCase();
      }),
    );
  });

  it("rejects a name with one character outside [A-Za-z0-9_-] at any position (property)", () => {
    fc.assert(
      fc.property(
        pad,
        allowedName(1, ROLE_NAME_MAX - 1),
        outside,
        fc.nat(),
        pad,
        (lead, base, char, position, trail) => {
          const index = position % (base.length + 1);
          const name = base.slice(0, index) + char + base.slice(index);
          const result = roleSchema.safeParse({ name: lead + name + trail });
          return (
            !result.success && result.error.issues.map((i) => i.message).includes(CHARSET_MESSAGE)
          );
        },
      ),
    );
  });

  it("rejects whitespace between two allowed characters (property)", () => {
    const space = fc.constantFrom(" ", "\t", "\u3000");
    fc.assert(
      fc.property(allowedName(1, 5), space, allowedName(1, 5), (left, whitespace, right) => {
        const result = roleSchema.safeParse({ name: left + whitespace + right });
        return (
          !result.success && result.error.issues.map((i) => i.message).includes(CHARSET_MESSAGE)
        );
      }),
    );
  });
});
