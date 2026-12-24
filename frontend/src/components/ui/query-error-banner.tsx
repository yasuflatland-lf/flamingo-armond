import Link from "next/link";
import { useTranslations } from "next-intl";
import { ErrorBanner } from "@/components/ui/error-banner";
import type { QueryErrorKind } from "@/lib/apollo/errors";
import { useBackendErrorText } from "@/lib/apollo/use-backend-error-text";

// Callers use different translation namespaces.
export type QueryErrorBannerCopy = {
  viewForbidden: string;
  sessionExpired: string;
  signInAgain: string;
  retry: string;
};

type QueryErrorBannerProps = {
  kind: QueryErrorKind | null;
  onRetry: () => void;
  copy: QueryErrorBannerCopy;
  testId: string;
  className?: string;
};

// Retrying a forbidden query would fail again without the required role.
export function QueryErrorBanner({
  kind,
  onRetry,
  copy,
  testId,
  className,
}: QueryErrorBannerProps) {
  const { textOf } = useBackendErrorText();
  const tErrors = useTranslations("Errors");
  if (!kind) return null;

  if (kind.kind === "forbidden") {
    return (
      <ErrorBanner className={className} data-testid={testId}>
        {copy.viewForbidden}
      </ErrorBanner>
    );
  }

  if (kind.kind === "unauthenticated") {
    return (
      <ErrorBanner className={className} data-testid={testId}>
        <span>{copy.sessionExpired}</span>{" "}
        <Link href="/login" className="underline">
          {copy.signInAgain}
        </Link>
      </ErrorBanner>
    );
  }

  return (
    <ErrorBanner className={className} data-testid={testId}>
      <span>{textOf(kind.error, tErrors("unknown"))}</span>
      <button type="button" className="ml-3 underline" onClick={() => onRetry()}>
        {copy.retry}
      </button>
    </ErrorBanner>
  );
}
