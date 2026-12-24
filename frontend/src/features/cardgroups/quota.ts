import type { useTranslations } from "next-intl";

export type CardgroupLimitReached = { status: "limit_reached"; limit: number; current: number };

export function toCardgroupLimitReached(payload: {
  limit: number;
  current: number;
}): CardgroupLimitReached {
  return { status: "limit_reached", limit: payload.limit, current: payload.current };
}

export type CardgroupsTranslator = ReturnType<typeof useTranslations<"Cardgroups">>;

export function formatCardgroupLimit(
  t: CardgroupsTranslator,
  { limit, current }: { limit: number; current: number },
): string {
  return t("limitReached", { limit, current });
}
