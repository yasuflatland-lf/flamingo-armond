import { CombinedGraphQLErrors } from "@apollo/client/errors";
import { liftGraphQLCodes } from "./graphql-errors";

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

export type BackendErrorKind =
  "network" | "unauthenticated" | "forbidden" | "internal" | "cancelled" | "other";

// null: nothing to show (no error, or only BAD_USER_INPUT errors for `knownFields`).
export function classifyBackendError(
  err: unknown,
  knownFields: readonly string[] = [],
): BackendErrorKind | null {
  if (!err) return null;
  if (!CombinedGraphQLErrors.is(err)) return "network";
  if (err.errors.length === 0) return "other";

  const codes = new Set<string | undefined>();
  for (const { extensions } of err.errors) {
    const code = extensionString(extensions, "code");
    const field = extensionString(extensions, "field");
    if (code === "BAD_USER_INPUT" && field !== undefined && knownFields.includes(field)) continue;
    codes.add(code);
  }
  if (codes.has("UNAUTHENTICATED")) return "unauthenticated";
  if (codes.has("FORBIDDEN")) return "forbidden";
  if (codes.has("INTERNAL")) return "internal";
  if (codes.has("CANCELLED")) return "cancelled";
  return codes.size ? "other" : null;
}

export type QueryErrorKind =
  { kind: "forbidden" } | { kind: "unauthenticated" } | { kind: "banner"; error: BackendErrorKind };

export function classifyQueryError(err: unknown): QueryErrorKind | null {
  const error = classifyBackendError(err);
  if (!error) return null;
  if (error === "forbidden" || error === "unauthenticated") return { kind: error };
  return { kind: "banner", error };
}

export type MutationAuthErrorKind = "forbidden" | "unauthenticated" | "other";

export function classifyMutationAuthError(err: unknown): MutationAuthErrorKind {
  const error = classifyBackendError(err);
  return error === "forbidden" || error === "unauthenticated" ? error : "other";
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
