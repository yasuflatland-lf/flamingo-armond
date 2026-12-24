import { defaultLocale, type Locale, toLocale } from "./config";

type Ranked = { tag: string; q: number };

// RFC 7231 defines q=0 as explicit rejection.
export function negotiateLocale(acceptLanguage: string | null | undefined): Locale {
  if (!acceptLanguage) return defaultLocale;

  const ranked: Ranked[] = acceptLanguage
    .split(",")
    .map((part) => {
      const segments = part.trim().split(";");
      const tag = (segments[0] ?? "").trim().toLowerCase();
      const qParam = segments.slice(1).find((p) => p.trim().startsWith("q="));
      const q = qParam ? Number.parseFloat(qParam.trim().slice(2)) : 1;
      return { tag, q: Number.isFinite(q) ? q : 0 };
    })
    .filter((r) => r.tag.length > 0 && r.q > 0)
    .sort((a, b) => b.q - a.q);

  for (const { tag } of ranked) {
    const primary = toLocale(tag.split("-")[0]);
    if (primary) return primary;
  }
  return defaultLocale;
}

// Keeping next/headers out lets us test locale precedence without a request context.
export function resolveLocale(
  cookieValue: string | null | undefined,
  acceptLanguage: string | null | undefined,
): Locale {
  return toLocale(cookieValue) ?? negotiateLocale(acceptLanguage);
}
