import type { ValidationResult } from "./validate-result";

type Step1ButtonState = {
  hasText: boolean;
  validating: boolean;
  result: ValidationResult | null;
  /**
   * True when the textarea was edited since the last successful validate. Only
   * inspected when `result?.valid === true`; it is ignored on every other
   * branch, so `{ result: null, isStale: true }` is a meaningless but harmless
   * input combination.
   */
  isStale: boolean;
};

type Step1ButtonAction = "validate" | "continue";

/**
 * Discriminated on `action`: a button with no action is always disabled, and a
 * button with an action is always enabled. This makes the phantom
 * `{ action: null, disabled: false }` state unrepresentable.
 */
type Step1ButtonSpec =
  | { action: null; labelKey: "validate" | "validating"; disabled: true }
  | { action: Step1ButtonAction; labelKey: "validate" | "import"; disabled: false };

/**
 * Pure state machine for the step-1 forward button. A string discriminant for
 * `action` (rather than a closure) keeps this trivially unit-testable; the
 * parent maps the discriminant to the real handler.
 *
 * The `valid + isStale` case falls back to "validate" so that editing the
 * textarea after a successful validate forces a re-validate before continuing.
 */
export function resolveStep1Button(state: Step1ButtonState): Step1ButtonSpec {
  if (!state.hasText) {
    return { labelKey: "validate", action: null, disabled: true };
  }
  if (state.validating) {
    return { labelKey: "validating", action: null, disabled: true };
  }
  if (state.result?.valid === true && !state.isStale) {
    return { labelKey: "import", action: "continue", disabled: false };
  }
  return { labelKey: "validate", action: "validate", disabled: false };
}
