import fc from "fast-check";
import { expect, it } from "vitest";
import { FIELD_ISSUE_CODES, fieldIssue, parseFieldIssue } from "./field-issue";

it("parseFieldIssue inverts fieldIssue for every code and value", () => {
  const values = fc.record({ min: fc.integer(), max: fc.integer() }, { requiredKeys: [] });
  fc.assert(
    fc.property(values, (bounds) => {
      for (const code of FIELD_ISSUE_CODES) {
        expect(parseFieldIssue(fieldIssue(code, bounds))).toEqual({ code, ...bounds });
      }
    }),
  );
});

it("parseFieldIssue returns null for text that is not a serialized issue", () => {
  fc.assert(
    fc.property(fc.string(), (text) => {
      let value: unknown;
      try {
        value = JSON.parse(text);
      } catch {
        value = null;
      }
      if (value && typeof value === "object" && "code" in value) {
        fc.pre(!FIELD_ISSUE_CODES.some((code) => code === value.code));
      }
      expect(parseFieldIssue(text)).toBeNull();
    }),
    {
      examples: [
        ["null"],
        ["[]"],
        ["{}"],
        ['{"code":"unknown"}'],
        ['{"code":"tooLong","max":"many"}'],
      ],
    },
  );
});
