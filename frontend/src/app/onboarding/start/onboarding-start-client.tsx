"use client";

import { useRouter } from "next/navigation";
import { useTranslations } from "next-intl";
import { type CSSProperties, useState } from "react";
import { OnboardingShell } from "@/components/onboarding/onboarding-shell";
import { BrandSplash } from "@/components/pwa/brand-splash";
import { AuthErrorBanner } from "@/components/ui/auth-error-banner";
import { Button } from "@/components/ui/button";
import { ErrorBanner } from "@/components/ui/error-banner";
import type { CatalogDeckFieldsFragment } from "@/features/catalog/documents";
import { useImportMasterAction } from "@/features/catalog/use-import-master-action";
import type { FragmentType } from "@/generated/fragment-masking";
import { learnPath, newCardgroupPath } from "@/lib/routes";
import { OnboardingDeckTile } from "./_components/onboarding-deck-tile";
import { useSeedDefaultStarters } from "./use-seed-default-starters";

// `id` is read at this level (React keys, per-cardgroup `importing` state); the
// rest of the fields travel as a masked `CatalogDeckFields` ref that `OnboardingDeckTile`
// unmasks — the same fragment the /catalog list row (`CatalogListItem`) unmasks.
type MasterCardgroupNode = { id: string } & FragmentType<typeof CatalogDeckFieldsFragment>;

interface OnboardingStartClientProps {
  cardgroups: MasterCardgroupNode[];
}

/**
 * First-run chooser for a just-onboarded user with no cardgroup yet. Centered hero: the real
 * FlamingoMark, the heading + subline, then a content-hugging brand-tint panel of
 * preset cardgroups (the hero path), and a subtle "start with our default decks" action.
 * Each preset card imports that preset via `useImportMasterAction` and, on success, navigates to
 * `/learn/{id}`; the secondary action seeds the published default-starter decks via
 * `useSeedDefaultStarters` and navigates to `/cardgroups` (or, when no default starters were
 * seeded, falls back to the create flow at `/cardgroups/new?welcome=1`). The preset imports and
 * the seed are serialized one at a time via `importingId` / `seeding`.
 */
export function OnboardingStartClient({ cardgroups }: OnboardingStartClientProps) {
  const t = useTranslations("OnboardingStart");
  const router = useRouter();
  const { seedDefaultStarters } = useSeedDefaultStarters();

  const [seeding, setSeeding] = useState(false);
  const [seedError, setSeedError] = useState<string | null>(null);
  const [seedAuthError, setSeedAuthError] = useState<"unauthenticated" | "forbidden" | null>(null);

  const importAction = useImportMasterAction({
    blocked: seeding,
    messages: { notFound: t("importNotFound"), rejected: t("importError") },
    onSuccess: (outcome) => router.push(learnPath(outcome.cardgroupId)),
  });
  const busy = importAction.importingId !== null || seeding;

  function handleStart(id: string) {
    if (busy) return;
    setSeedError(null);
    setSeedAuthError(null);
    return importAction.start(id);
  }

  async function handleStartWithDefaults() {
    if (busy) return;
    importAction.clearErrors();
    setSeedError(null);
    setSeedAuthError(null);
    setSeeding(true);

    const outcome = await seedDefaultStarters();

    switch (outcome.status) {
      case "success":
        // Leave seeding true — the navigation will unmount this component.
        // count === 0 means no default starters were seeded (none configured, or the
        // idempotency no-op), so fall back to the create flow rather than stranding the
        // user on a possibly-empty /cardgroups list.
        router.push(outcome.count === 0 ? newCardgroupPath({ welcome: true }) : "/cardgroups");
        return;
      case "auth":
        setSeedAuthError(outcome.kind);
        setSeeding(false);
        return;
      case "rejected":
        setSeedError(t("seedError"));
        setSeeding(false);
        return;
    }
  }

  const importError = importAction.error ?? seedError;
  const importAuthError = importAction.authError ?? seedAuthError;

  const hasBanner = importAuthError !== null || importError !== null;

  return (
    <>
      {/* Full-viewport coral splash held from the moment a cardgroup import or
          default-deck seed starts until this component unmounts on the success
          navigation. On any failure outcome, the handler resets importingId /
          seeding, tearing the splash down so the error banner becomes visible.
          Rendered outside the hero container so the fixed overlay never
          participates in its flow. */}
      {busy ? (
        <BrandSplash label={t("starting")}>
          <p className="text-sm opacity-80">{t("starting")}</p>
        </BrandSplash>
      ) : null}

      <OnboardingShell heading={t("heading")} subline={t("subline")}>
        {hasBanner && (
          <div className="mt-6 space-y-6 text-left">
            {importAuthError ? (
              <AuthErrorBanner
                testId="onboarding-import-auth-error"
                message={t("sessionExpired")}
                signInLabel={t("signInAgain")}
              />
            ) : null}
            {importError ? (
              <ErrorBanner data-testid="onboarding-import-error">{importError}</ErrorBanner>
            ) : null}
          </div>
        )}

        <section className="mt-11" aria-labelledby="onboarding-preset-title">
          <div className="mx-auto w-fit max-w-full rounded-2xl border border-brand-tint-border bg-brand-tint p-6 text-left">
            <h2
              id="onboarding-preset-title"
              className="text-xs font-semibold uppercase tracking-[0.08em] text-brand-tint-foreground"
            >
              {t("presetLabel")}
            </h2>
            <ul
              className="mt-4 flex flex-wrap justify-center gap-4 sm:gap-5"
              data-testid="onboarding-deck-list"
            >
              {cardgroups.map((node, index) => (
                <OnboardingDeckTile
                  key={node.id}
                  node={node}
                  importing={importAction.importingId === node.id}
                  onImport={handleStart}
                  className="w-[17rem] motion-safe:animate-in motion-safe:fade-in motion-safe:slide-in-from-bottom-2 motion-safe:duration-500"
                  style={{ animationDelay: `${Math.min(index, 5) * 70}ms` } satisfies CSSProperties}
                />
              ))}
            </ul>
          </div>
        </section>

        <p className="mt-8 text-sm text-muted-foreground">
          {t("or")}{" "}
          <Button
            variant="link"
            className="h-auto p-0 align-baseline text-sm font-medium"
            onClick={handleStartWithDefaults}
            disabled={busy}
            data-testid="onboarding-start-defaults"
          >
            {t("startWithDefaults")} →
          </Button>
        </p>
      </OnboardingShell>
    </>
  );
}
