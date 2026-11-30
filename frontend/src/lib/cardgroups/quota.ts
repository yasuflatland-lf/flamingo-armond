import type { useTranslations } from "next-intl";

/** Shared outcome for mutations that return CardgroupLimitReachedError. */
export type CardgroupLimitReached = { status: "limit_reached"; limit: number; current: number };

/** Extracts the quota counts from the GraphQL payload. */
export function toCardgroupLimitReached(payload: {
  limit: number;
  current: number;
}): CardgroupLimitReached {
  return { status: "limit_reached", limit: payload.limit, current: payload.current };
}

export type CardgroupsTranslator = ReturnType<typeof useTranslations<"Cardgroups">>;

/** Formats Cardgroups.limitReached with the quota and current count. */
export function formatCardgroupLimit(
  t: CardgroupsTranslator,
  { limit, current }: { limit: number; current: number },
): string {
  return t("limitReached", { limit, current });
}
