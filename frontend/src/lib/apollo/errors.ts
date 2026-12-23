import { CombinedGraphQLErrors } from "@apollo/client/errors";
import { liftGraphQLCodes } from "./graphql-errors";

const NETWORK_ERROR = "Could not reach the server. Please try again.";

function extensionString(
  extensions: Record<string, unknown> | undefined,
  key: string,
): string | undefined {
  const value = extensions?.[key];
  return typeof value === "string" ? value : undefined;
}

export function getBackendFieldErrors(err: unknown): Record<string, string> {
  if (!CombinedGraphQLErrors.is(err)) return {};
  const out: Record<string, string> = {};
  for (const ge of err.errors) {
    const code = extensionString(ge.extensions, "code");
    const field = extensionString(ge.extensions, "field");
    if (code === "BAD_USER_INPUT" && field) {
      out[field] = ge.message;
    }
  }
  return out;
}

// True when every GraphQL error in `err` is a BAD_USER_INPUT whose `field` is one of `fields`.
export function isHandledFieldError(err: unknown, fields: readonly string[]): boolean {
  if (!CombinedGraphQLErrors.is(err) || err.errors.length === 0) return false;
  return err.errors.every((ge) => {
    const code = extensionString(ge.extensions, "code");
    const field = extensionString(ge.extensions, "field");
    return code === "BAD_USER_INPUT" && field !== undefined && fields.includes(field);
  });
}

export function getBackendErrorBanner(err: unknown): string | undefined {
  if (!err) return undefined;
  if (!CombinedGraphQLErrors.is(err)) return NETWORK_ERROR;
  let internalMsg: string | undefined;
  let authMsg: string | undefined;
  let firstNonFieldMsg: string | undefined;
  for (const ge of err.errors) {
    const code = extensionString(ge.extensions, "code");
    const field = extensionString(ge.extensions, "field");
    if (code === "INTERNAL") {
      internalMsg ??= ge.message;
    } else if (code === "UNAUTHENTICATED") {
      authMsg ??= "Your session expired. Please sign in again.";
    } else if (code !== "BAD_USER_INPUT" || !field) {
      firstNonFieldMsg ??= ge.message;
    }
  }
  return internalMsg ?? authMsg ?? firstNonFieldMsg;
}

export type QueryErrorKind =
  { kind: "forbidden" } | { kind: "unauthenticated" } | { kind: "banner"; message: string };

export function classifyQueryError(err: unknown): QueryErrorKind | null {
  if (!err) return null;
  if (CombinedGraphQLErrors.is(err)) {
    for (const ge of err.errors) {
      const code = extensionString(ge.extensions, "code");
      if (code === "FORBIDDEN") return { kind: "forbidden" };
      if (code === "UNAUTHENTICATED") return { kind: "unauthenticated" };
    }
  }
  return {
    kind: "banner",
    message: getBackendErrorBanner(err) ?? "An unexpected error occurred. Please try again.",
  };
}

export type MutationAuthErrorKind = "forbidden" | "unauthenticated" | "other";

export function classifyMutationAuthError(err: unknown): MutationAuthErrorKind {
  if (CombinedGraphQLErrors.is(err)) {
    for (const ge of err.errors) {
      const code = extensionString(ge.extensions, "code");
      if (code === "FORBIDDEN") return "forbidden";
      if (code === "UNAUTHENTICATED") return "unauthenticated";
    }
  }
  return "other";
}

export type MutationAuthKind = Exclude<MutationAuthErrorKind, "other">;

export type MutationCatchOutcome<Kind extends MutationAuthKind = MutationAuthKind> =
  { status: "auth"; kind: Kind } | { status: "rejected" };

// Backend error messages may echo user input, so omit err.message from logs.
export function classifyAndLogAuthOutcome<Kind extends MutationAuthKind = MutationAuthKind>(
  err: unknown,
  scope: string,
  op: string,
  extra?: Record<string, unknown>,
): MutationCatchOutcome<Kind> {
  const kind = classifyMutationAuthError(err);
  if (kind !== "other") return { status: "auth", kind: kind as Kind };
  console.warn(`[${scope}] ${op} rejected`, {
    ...extra,
    name: err instanceof Error ? err.name : "unknown",
    codes: liftGraphQLCodes(err),
  });
  return { status: "rejected" };
}

// Pass translated copy so the i18n namespace stays at the call site.
export function mutationAuthBanner(
  err: unknown,
  copy: { forbidden: string; unauthenticated: string; fallback: string },
): string {
  switch (classifyMutationAuthError(err)) {
    case "forbidden":
      return copy.forbidden;
    case "unauthenticated":
      return copy.unauthenticated;
    default:
      return copy.fallback;
  }
}
