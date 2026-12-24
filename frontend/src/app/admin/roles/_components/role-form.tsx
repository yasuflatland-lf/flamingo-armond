"use client";

import { useForm } from "@tanstack/react-form";
import { useTranslations } from "next-intl";
import { Button } from "@/components/ui/button";
import { DirtyStateBridge } from "@/lib/forms/dirty-state-bridge";
import { FormField } from "@/lib/forms/form-field";
import { submitFormHandler, wrapSubmit } from "@/lib/forms/submit-handler";
import { roleSchema } from "@/schemas/role";

type RoleFormProps = {
  defaultValues: { name: string };
  submit: (values: { name: string }) => Promise<void>;
  submitLabel: string;
  submitting?: boolean;
  readOnly?: boolean;
  onCancel?: () => void;
  onDirtyChange?: (dirty: boolean) => void;
  onEdit?: () => void;
};

export function RoleForm({
  defaultValues,
  submit,
  submitLabel,
  submitting = false,
  readOnly = false,
  onCancel,
  onDirtyChange,
  onEdit,
}: RoleFormProps) {
  const t = useTranslations("Admin");
  const tCommon = useTranslations("Common");
  const nameSchema = roleSchema.shape.name;

  const form = useForm({
    defaultValues: {
      name: defaultValues.name,
    },
    listeners: {
      onChange: () => onEdit?.(),
    },
    onSubmit: async ({ value }) => {
      await wrapSubmit("role-form", submit)(value);
    },
  });

  return (
    <form onSubmit={submitFormHandler(form)} className="space-y-4">
      <form.Field name="name" validators={{ onChange: nameSchema, onBlur: nameSchema }}>
        {(field) => (
          <FormField
            field={field}
            label={t("roleNameLabel")}
            disabled={readOnly}
            placeholder={t("roleNamePlaceholder")}
          />
        )}
      </form.Field>

      <div className="flex items-center gap-2">
        <Button type="submit" variant="brand" disabled={submitting || readOnly}>
          {submitting ? tCommon("saving") : submitLabel}
        </Button>
        {onCancel ? (
          <Button type="button" variant="outline" onClick={onCancel}>
            {tCommon("cancel")}
          </Button>
        ) : null}
      </div>
      <form.Subscribe selector={(state) => state.isDirty}>
        {(dirty) => <DirtyStateBridge dirty={dirty} onDirtyChange={onDirtyChange} />}
      </form.Subscribe>
    </form>
  );
}
