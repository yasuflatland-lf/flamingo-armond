"use client";

import { useForm } from "@tanstack/react-form";
import { useTranslations } from "next-intl";
import { useMemo } from "react";
import { Button } from "@/components/ui/button";
import { ErrorBanner } from "@/components/ui/error-banner";
import { getBackendFieldErrors, isTargetIdField } from "@/lib/apollo/errors";
import type { ValidationError } from "@/lib/apollo/mutation-outcome";
import { useBackendErrorText } from "@/lib/apollo/use-backend-error-text";
import { DirtyStateBridge } from "@/lib/forms/dirty-state-bridge";
import { FormField } from "@/lib/forms/form-field";
import { submitFormHandler, wrapSubmit } from "@/lib/forms/submit-handler";
import { cardSchema } from "@/schemas/card";

type Mode = "create" | "edit";
const CARD_FORM_FIELDS: readonly string[] = ["front", "back"];

export type CardFormProps = {
  mode: Mode;
  defaultValues: { front: string; back: string };
  idPrefix?: string;
  submit: (values: { front: string; back: string }) => Promise<void>;
  submitLabel?: string;
  submitting?: boolean;
  error?: unknown;
  validationError?: ValidationError | null;
  onCancel?: () => void;
  onDirtyChange?: (dirty: boolean) => void;
};

export function CardForm({
  mode,
  defaultValues,
  idPrefix = "",
  submit,
  submitLabel,
  submitting = false,
  error,
  validationError,
  onCancel,
  onDirtyChange,
}: CardFormProps) {
  const t = useTranslations("Cards");
  const { bannerOf } = useBackendErrorText();
  const tErrors = useTranslations("Errors");
  const tValidation = useTranslations("Validation");
  const tCommon = useTranslations("Common");
  const resolvedLabel = submitLabel ?? (mode === "create" ? t("add") : tCommon("save"));
  const schema = cardSchema;
  const frontSchema = schema.shape.front;
  const backSchema = schema.shape.back;

  const fieldErrors = useMemo(() => getBackendFieldErrors(error), [error]);
  const bannerError =
    validationError && !CARD_FORM_FIELDS.includes(validationError.field)
      ? isTargetIdField(validationError.field)
        ? tErrors("notFound")
        : validationError.message
      : bannerOf(error, t(mode === "create" ? "addFailed" : "saveFailed"), CARD_FORM_FIELDS);

  const form = useForm({
    defaultValues: { front: defaultValues.front, back: defaultValues.back },
    onSubmit: async ({ value }) => {
      await wrapSubmit("card-form", submit)(value);
    },
  });

  return (
    <form onSubmit={submitFormHandler(form)} className="space-y-3">
      {bannerError ? <ErrorBanner>{bannerError}</ErrorBanner> : null}

      <form.Field name="front" validators={{ onChange: frontSchema, onBlur: frontSchema }}>
        {(field) => (
          <FormField
            field={field}
            label={t("frontLabel")}
            idOverride={`${idPrefix}${field.name}-field`}
            className="space-y-1"
            autoFocus={mode === "create"}
            backendError={
              validationError?.field === "front"
                ? validationError.message
                : fieldErrors.front
                  ? tValidation("rejected")
                  : undefined
            }
          />
        )}
      </form.Field>

      <form.Field name="back" validators={{ onChange: backSchema, onBlur: backSchema }}>
        {(field) => (
          <FormField
            field={field}
            label={t("backLabel")}
            idOverride={`${idPrefix}${field.name}-field`}
            className="space-y-1"
            backendError={
              validationError?.field === "back"
                ? validationError.message
                : fieldErrors.back
                  ? tValidation("rejected")
                  : undefined
            }
          />
        )}
      </form.Field>

      <div className="flex items-center gap-2">
        <Button type="submit" variant="brand" disabled={submitting}>
          {submitting ? tCommon("saving") : resolvedLabel}
        </Button>
        {onCancel && (
          <Button type="button" variant="outline" onClick={onCancel}>
            {tCommon("cancel")}
          </Button>
        )}
      </div>
      <form.Subscribe selector={(state) => state.isDirty}>
        {(dirty) => <DirtyStateBridge dirty={dirty} onDirtyChange={onDirtyChange} />}
      </form.Subscribe>
    </form>
  );
}
