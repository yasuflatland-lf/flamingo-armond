"use client";

import { useTranslations } from "next-intl";
import { useCallback, useState } from "react";
import type { UpdateProfileInput } from "@/generated/graphql";
import type { ValidationError } from "@/lib/apollo/mutation-outcome";
import { useBackendErrorText } from "@/lib/apollo/use-backend-error-text";
import { useUpdateProfile } from "./use-update-profile";

type UseUpdateProfileSubmitParams = {
  // A stable onSuccess callback keeps submit stable across renders.
  onSuccess: () => void;
  // Profile and Onboarding use different translations for expired sessions.
  sessionExpiredMessage: string;
  rejectionLabel: string;
};

/** {@link useUpdateProfile} */
export function useUpdateProfileSubmit({
  onSuccess,
  sessionExpiredMessage,
  rejectionLabel,
}: UseUpdateProfileSubmitParams) {
  const { textOf } = useBackendErrorText();
  const tValidation = useTranslations("Validation");
  const tCommon = useTranslations("Common");
  const { submit: submitProfile, loading, reset: resetMutation } = useUpdateProfile();

  const [validationError, setValidationError] = useState<ValidationError | null>(null);

  const [bannerMessage, setBannerMessage] = useState<string | null>(null);

  const submit = useCallback(
    async (input: UpdateProfileInput): Promise<void> => {
      setValidationError(null);
      setBannerMessage(null);

      const outcome = await submitProfile(input);

      switch (outcome.status) {
        case "success":
          onSuccess();
          return;
        case "validation":
          setValidationError({ field: outcome.field, message: tValidation("rejected") });
          return;
        case "unauthenticated":
          setBannerMessage(sessionExpiredMessage);
          return;
        case "unexpected":
          setBannerMessage(tCommon("somethingWentWrong"));
          return;
        case "rejected":
          setBannerMessage(textOf(outcome.kind, tCommon("somethingWentWrong")));
          // Throwing keeps TanStack Form from marking a rejected submission as successful.
          throw new Error(rejectionLabel);
      }
    },
    [submitProfile, onSuccess, sessionExpiredMessage, rejectionLabel, tCommon, textOf, tValidation],
  );

  const reset = useCallback(() => {
    setValidationError(null);
    setBannerMessage(null);
    resetMutation();
  }, [resetMutation]);

  const fieldErrors: Record<string, string | undefined> = validationError
    ? { [validationError.field]: validationError.message }
    : {};

  return { submit, validationError, bannerMessage, fieldErrors, loading, reset };
}
