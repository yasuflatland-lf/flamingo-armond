import { describe, expect, it } from "vitest";
import { resolveStep1Button } from "./step1-button";

describe("resolveStep1Button", () => {
  it("empty: text blank -> validate, no action, disabled", () => {
    expect(
      resolveStep1Button({ hasText: false, validating: false, result: null, isStale: false }),
    ).toEqual({ labelKey: "validate", action: null, disabled: true });
  });

  it("ready: text present, not yet validated -> validate, validate action, enabled", () => {
    expect(
      resolveStep1Button({ hasText: true, validating: false, result: null, isStale: false }),
    ).toEqual({ labelKey: "validate", action: "validate", disabled: false });
  });

  it("validating: request in flight -> validating, no action, disabled", () => {
    expect(
      resolveStep1Button({ hasText: true, validating: true, result: null, isStale: false }),
    ).toEqual({ labelKey: "validating", action: null, disabled: true });
  });

  it("valid + fresh: -> import, continue action, enabled", () => {
    expect(
      resolveStep1Button({
        hasText: true,
        validating: false,
        result: {
          __typename: "CardImportValidationResult",
          valid: true,
          parsedCards: [],
          errors: [],
        },
        isStale: false,
      }),
    ).toEqual({ labelKey: "import", action: "continue", disabled: false });
  });

  it("valid but stale (edited since validate): -> validate, validate action, enabled", () => {
    expect(
      resolveStep1Button({
        hasText: true,
        validating: false,
        result: {
          __typename: "CardImportValidationResult",
          valid: true,
          parsedCards: [],
          errors: [],
        },
        isStale: true,
      }),
    ).toEqual({ labelKey: "validate", action: "validate", disabled: false });
  });

  it("invalid: -> validate (re-run), validate action, enabled", () => {
    expect(
      resolveStep1Button({
        hasText: true,
        validating: false,
        result: {
          __typename: "CardImportValidationResult",
          valid: false,
          parsedCards: [],
          errors: [{ __typename: "CardImportError", line: 1, message: "x", kind: "HARD" as const }],
        },
        isStale: false,
      }),
    ).toEqual({ labelKey: "validate", action: "validate", disabled: false });
  });
});
