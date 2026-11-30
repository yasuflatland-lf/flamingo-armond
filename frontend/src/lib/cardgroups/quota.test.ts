import { createTranslator } from "next-intl";
import { expect, it } from "vitest";
import enMessages from "../../../messages/en.json";
import jaMessages from "../../../messages/ja.json";
import { formatCardgroupLimit, toCardgroupLimitReached } from "./quota";

it("builds the quota outcome from the mutation payload", () => {
  expect(toCardgroupLimitReached({ limit: 5, current: 5 })).toEqual({
    status: "limit_reached",
    limit: 5,
    current: 5,
  });
});

it.each([
  { locale: "en", messages: enMessages },
  { locale: "ja", messages: jaMessages },
] as const)("formats the current count and limit in $locale", ({ locale, messages }) => {
  const t = createTranslator({ locale, messages, namespace: "Cardgroups" });
  expect(formatCardgroupLimit(t, { limit: 5, current: 7 })).toBe(
    messages.Cardgroups.limitReached.replace("{limit}", "5").replace("{current}", "7"),
  );
});
