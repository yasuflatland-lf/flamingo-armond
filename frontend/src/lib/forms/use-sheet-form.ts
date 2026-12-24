"use client";

import { useTranslations } from "next-intl";
import { useCallback, useState } from "react";
import type { ValidationError, ValidationFailure } from "@/lib/apollo/mutation-outcome";

function isValidationOutcome(outcome: { status: string }): outcome is ValidationFailure {
  return outcome.status === "validation" && "field" in outcome && "message" in outcome;
}

export function useSheetForm(onSuccess: () => void) {
  const tValidation = useTranslations("Validation");
  const [validationError, setValidationError] = useState<ValidationError | null>(null);
  const clearValidationError = useCallback(() => setValidationError(null), []);

  const run = useCallback(
    async <T extends { status: string }>(submit: () => Promise<T>): Promise<T> => {
      setValidationError(null);
      const outcome = await submit();
      if (outcome.status === "success") {
        onSuccess();
      } else if (isValidationOutcome(outcome)) {
        setValidationError({ field: outcome.field, message: tValidation("rejected") });
      }
      return outcome;
    },
    [onSuccess, tValidation],
  );

  return { validationError, setValidationError, clearValidationError, run };
}
