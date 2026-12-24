"use client";

import { useLocale, useTranslations } from "next-intl";
import { useId, useTransition } from "react";
import { Label } from "@/components/ui/label";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { locales, toLocale } from "@/i18n/config";
import { setUserLocale } from "@/i18n/locale-actions";

export function LanguageSwitcher() {
  const t = useTranslations("Language");
  const currentLocale = useLocale();
  const [isPending, startTransition] = useTransition();
  const triggerId = useId();

  function handleValueChange(value: string) {
    const next = toLocale(value);
    if (next === null) {
      console.warn("[LanguageSwitcher] ignoring unsupported locale value:", value);
      return;
    }
    // Await the action so a second selection cannot race the first.
    // Next.js re-renders the route on cookie writes, so no refresh is needed.
    startTransition(async () => {
      try {
        await setUserLocale(next);
      } catch (error) {
        console.error("[LanguageSwitcher] setUserLocale failed:", error);
      }
    });
  }

  return (
    <div className="flex flex-col gap-2">
      <Label htmlFor={triggerId}>{t("label")}</Label>
      <Select value={currentLocale} onValueChange={handleValueChange} disabled={isPending}>
        <SelectTrigger id={triggerId} className="w-full sm:w-56">
          <SelectValue />
        </SelectTrigger>
        <SelectContent>
          {locales.map((locale) => (
            <SelectItem key={locale} value={locale}>
              {t(locale)}
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
    </div>
  );
}
