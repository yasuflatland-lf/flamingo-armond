import { createHash } from "node:crypto";
import fc from "fast-check";
import { describe, expect, it } from "vitest";
import { sha256Hex } from "./sha256";

describe("sha256Hex", () => {
  it('matches node:crypto createHash("sha256") for any string (property)', async () => {
    const strings = fc.string({
      unit: fc.constantFrom("a", "\0", "\u00e9", "\u65e5", "\u{1f600}"),
      maxLength: 80,
    });
    await fc.assert(
      fc.asyncProperty(strings, async (s) => {
        expect(await sha256Hex(s)).toBe(createHash("sha256").update(s, "utf8").digest("hex"));
      }),
    );
  });
});
