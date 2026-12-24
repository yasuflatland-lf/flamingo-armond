"use client";

import { useForm } from "@tanstack/react-form";
import { useRouter } from "next/navigation";
import { useTranslations } from "next-intl";
import { useCallback, useState } from "react";
import { OnboardingShell } from "@/app/onboarding/_components/onboarding-shell";
import { Button } from "@/components/ui/button";
import { ErrorBanner } from "@/components/ui/error-banner";
import { useUpdateProfileSubmit } from "@/features/profile/use-update-profile-submit";
import { FormField } from "@/lib/forms/form-field";
import { submitFormHandler } from "@/lib/forms/submit-handler";
import { updateProfileSchema } from "@/schemas/profile";

export function OnboardingForm() {
  const router = useRouter();
  const t = useTranslations("Onboarding");
  const tCommon = useTranslations("Common");

  // Apollo clears loading before navigation unmounts the form, so loading alone can re-enable the button.
  const [navigating, setNavigating] = useState(false);

  const onSuccess = useCallback(() => {
    setNavigating(true);
    router.push("/onboarding/start");
  }, [router]);

  const { submit, bannerMessage, fieldErrors, loading } = useUpdateProfileSubmit({
    onSuccess,
    sessionExpiredMessage: t("sessionExpired"),
    rejectionLabel: "[OnboardingForm] update profile rejected",
  });

  const displayNameSchema = updateProfileSchema.shape.displayName;

  const form = useForm({
    defaultValues: {
      displayName: "",
    },
    onSubmit: async ({ value }) => {
      await submit({
        displayName: value.displayName,
      });
    },
  });

  return (
    <OnboardingShell heading={t("welcome")} subline={t("subtitle")}>
      <form
        onSubmit={submitFormHandler(form)}
        className="mx-auto mt-8 w-full max-w-[420px] space-y-4 rounded-2xl border border-border/70 bg-card p-6 text-left shadow-[0_1px_2px_rgba(0,0,0,0.04),0_12px_32px_-12px_rgba(0,0,0,0.12)] sm:p-8"
      >
        {bannerMessage ? <ErrorBanner>{bannerMessage}</ErrorBanner> : null}

        <form.Field
          name="displayName"
          validators={{ onChange: displayNameSchema, onBlur: displayNameSchema }}
        >
          {(field) => (
            <FormField
              field={field}
              label={t("displayName")}
              backendError={fieldErrors.displayName}
              hint={<p className="text-sm text-muted-foreground">{t("displayNameHint")}</p>}
            />
          )}
        </form.Field>

        <Button
          type="submit"
          variant="brand"
          disabled={loading || navigating}
          data-testid="onboarding-submit"
          className="w-full"
        >
          {loading || navigating ? tCommon("saving") : t("continue")}
        </Button>
      </form>
    </OnboardingShell>
  );
}
