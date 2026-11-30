"use client";

import { useCallback, useState } from "react";

/** Field-level validation error surfaced inline under a form control. */
export type ValidationError = { field: string; message: string };

function isValidationOutcome(outcome: {
  status: string;
}): outcome is { status: "validation"; field: string; message: string } {
  return outcome.status === "validation" && "field" in outcome && "message" in outcome;
}

/**
 * Owns one sheet/form's field-level `validationError` and routes a mutation
 * outcome union. `run(submit)` clears the error, awaits `submit()`, then:
 * `success` → calls `onSuccess`; `validation` → stores the field error; any
 * other status → leaves the error cleared and returns the (concrete) outcome so
 * the caller can handle its own extra variants (`unexpected` / `rejected` /
 * `auth` / `unauthenticated` / …).
 */
export function useSheetForm(onSuccess: () => void) {
  const [validationError, setValidationError] = useState<ValidationError | null>(null);
  const clearValidationError = useCallback(() => setValidationError(null), []);

  const run = useCallback(
    async <T extends { status: string }>(submit: () => Promise<T>): Promise<T> => {
      setValidationError(null);
      const outcome = await submit();
      if (outcome.status === "success") {
        onSuccess();
      } else if (isValidationOutcome(outcome)) {
        setValidationError({ field: outcome.field, message: outcome.message });
      }
      return outcome;
    },
    [onSuccess],
  );

  return { validationError, setValidationError, clearValidationError, run };
}
