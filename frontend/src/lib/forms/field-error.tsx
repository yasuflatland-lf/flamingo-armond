import { useTranslations } from "next-intl";
import { parseFieldIssue } from "@/schemas/field-issue";

function hasMessage(value: unknown): value is { message: string } {
  return typeof (value as { message?: unknown })?.message === "string";
}

type FieldErrorProps = { zodErrors: unknown[]; backendError?: string };

export function FieldError({ zodErrors, backendError }: FieldErrorProps) {
  const t = useTranslations("Validation");
  const error = zodErrors.find(hasMessage);
  let msg = backendError;
  if (error) {
    const issue = parseFieldIssue(error.message);
    if (issue) {
      const { code, ...values } = issue;
      msg = t(code, values);
    } else {
      msg = t("invalid");
    }
  }
  if (!msg) return null;
  return <p className="text-sm text-destructive">{msg}</p>;
}
