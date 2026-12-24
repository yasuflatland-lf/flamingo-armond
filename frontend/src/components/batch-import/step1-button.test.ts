import { describe, expect, it } from "vitest";
import { resolveStep1Button } from "./step1-button";

describe("resolveStep1Button", () => {
  describe("follows the button rules in all 24 states", () => {
    const flags = [false, true];
    const results = [
      null,
      ...flags.map((valid) => ({
        __typename: "CardImportValidationResult" as const,
        valid,
        parsedCards: [],
        errors: [],
      })),
    ];
    const states = flags.flatMap((hasText) =>
      flags.flatMap((validating) =>
        flags.flatMap((isStale) =>
          results.map((result) => ({
            hasText,
            validating,
            isStale,
            result,
            valid: result?.valid ?? null,
          })),
        ),
      ),
    );

    it.each(states)(
      "hasText=$hasText validating=$validating isStale=$isStale valid=$valid",
      ({ hasText, validating, result, isStale }) => {
        let expected: ReturnType<typeof resolveStep1Button>;
        if (!hasText) {
          expected = { labelKey: "validate", action: null, disabled: true };
        } else if (validating) {
          expected = { labelKey: "validating", action: null, disabled: true };
        } else if (result?.valid === true && !isStale) {
          expected = { labelKey: "import", action: "continue", disabled: false };
        } else {
          expected = { labelKey: "validate", action: "validate", disabled: false };
        }
        expect(resolveStep1Button({ hasText, validating, result, isStale })).toEqual(expected);
      },
    );
  });
});
