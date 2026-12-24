"use client";

import { useRouter } from "next/navigation";
import { useTranslations } from "next-intl";
import { CardgroupForm } from "@/app/cardgroups/_components/cardgroup-form";
import { useCreateCardgroupForm } from "@/app/cardgroups/use-create-cardgroup-form";
import { FlamingoMark } from "@/components/brand/flamingo-mark";
import { AuthErrorBanner } from "@/components/ui/auth-error-banner";
import { ErrorBanner } from "@/components/ui/error-banner";
import { formatCardgroupLimit } from "@/features/cardgroups/quota";
import { cardgroupEditPath, withCardgroupParam } from "@/lib/routes";

interface NewCardgroupClientProps {
  showWelcome?: boolean;
  returnTo: string | null;
}

export function NewCardgroupClient({ showWelcome = false, returnTo }: NewCardgroupClientProps) {
  const router = useRouter();
  const t = useTranslations("Cardgroups");
  const tCommon = useTranslations("Common");

  // See .claude/rules/frontend-rsc-error-handling.md for the auth error policy.
  const { submit, loading, validationError, authError, limitError, unexpectedError } =
    useCreateCardgroupForm();

  const formattedLimitError = limitError ? formatCardgroupLimit(t, limitError) : null;

  const unexpectedMessage = unexpectedError ? tCommon("somethingWentWrong") : null;

  async function handleSubmit(values: { name: string }) {
    const outcome = await submit(values);

    if (outcome.status === "success") {
      if (returnTo) {
        router.push(withCardgroupParam(returnTo, outcome.cardgroupId));
        return;
      }
      router.push(cardgroupEditPath(outcome.cardgroupId));
      router.refresh();
    }
  }

  return (
    <main className="p-8">
      {showWelcome ? (
        <section
          aria-labelledby="welcome-heading"
          className="mb-8 rounded-2xl border border-brand-tint-border bg-brand-tint p-6 sm:p-8"
        >
          <div className="flex items-start gap-4">
            <FlamingoMark aria-hidden="true" className="size-10 shrink-0" />
            <div>
              <h1 id="welcome-heading" className="text-2xl font-semibold tracking-tight">
                {t("welcomeHeading")}
              </h1>
              <p className="mt-2 text-sm text-muted-foreground">{t("welcomeDesc")}</p>
            </div>
          </div>
        </section>
      ) : (
        <h1 className="mb-6 text-2xl font-semibold" data-testid="new-cardgroup-page-heading">
          {t("newCardgroup")}
        </h1>
      )}

      {authError ? (
        <AuthErrorBanner
          className="mb-4"
          testId="cardgroup-new-auth-error"
          message={authError === "unauthenticated" ? t("sessionExpired") : t("noPermission")}
          signInLabel={t("signInAgain")}
        />
      ) : null}

      {formattedLimitError ? (
        <ErrorBanner className="mb-4" data-testid="cardgroup-new-limit-error">
          {formattedLimitError}
        </ErrorBanner>
      ) : null}

      {unexpectedMessage ? (
        <ErrorBanner className="mb-4" data-testid="cardgroup-new-unexpected-payload-error">
          {unexpectedMessage}
        </ErrorBanner>
      ) : null}

      <CardgroupForm
        mode="create"
        defaultValues={{ name: "" }}
        submit={handleSubmit}
        submitting={loading}
        validationError={validationError}
      />
    </main>
  );
}
