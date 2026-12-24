"use client";

import { useTranslations } from "next-intl";
import { useCallback, useState } from "react";
import type { MutationAuthKind } from "@/lib/apollo/errors";
import type { ValidationError } from "@/lib/apollo/mutation-outcome";
import type { CreateCardgroupOutcome } from "./use-create-cardgroup";
import { useCreateCardgroup } from "./use-create-cardgroup";

export function useCreateCardgroupForm() {
  const tValidation = useTranslations("Validation");
  const { create: createCardgroup, loading } = useCreateCardgroup();

  const [validationError, setValidationError] = useState<ValidationError | null>(null);
  const [authError, setAuthError] = useState<MutationAuthKind | null>(null);
  const [limitError, setLimitError] = useState<{ limit: number; current: number } | null>(null);
  const [unexpectedError, setUnexpectedError] = useState<"unexpected" | "rejected" | null>(null);

  const reset = useCallback(() => {
    setValidationError(null);
    setAuthError(null);
    setLimitError(null);
    setUnexpectedError(null);
  }, []);

  const submit = useCallback(
    async (values: { name: string }): Promise<CreateCardgroupOutcome> => {
      reset();
      const outcome = await createCardgroup(values.name);

      switch (outcome.status) {
        case "validation":
          setValidationError({ field: outcome.field, message: tValidation("rejected") });
          break;
        case "auth":
          setAuthError(outcome.kind);
          break;
        case "limit_reached":
          setLimitError({ limit: outcome.limit, current: outcome.current });
          break;
        case "unexpected":
          setUnexpectedError("unexpected");
          break;
        case "rejected":
          setUnexpectedError("rejected");
          break;
        case "success":
          break;
      }

      return outcome;
    },
    [createCardgroup, reset, tValidation],
  );

  return {
    submit,
    loading,
    validationError,
    authError,
    limitError,
    unexpectedError,
    reset,
  };
}
