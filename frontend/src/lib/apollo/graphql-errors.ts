import { CombinedGraphQLErrors } from "@apollo/client/errors";
import { redirect } from "next/navigation";

export const DISPLAY_NAME_REQUIRED_CODE = "DISPLAY_NAME_REQUIRED";
export const ONBOARDING_PATH = "/onboarding";

// Backend messages may echo user input, while extensions.code is a fixed enum from the server resolver layer.
export function liftGraphQLCodes(err: unknown): string[] {
  if (!CombinedGraphQLErrors.is(err)) return [];
  const codes: string[] = [];
  for (const entry of err.errors) {
    const code = entry?.extensions?.code;
    if (typeof code === "string") codes.push(code);
  }
  return codes;
}

function parseGqlErrors(err: unknown): Array<{ extensions?: { code?: string } }> | null {
  if (!(err instanceof Error)) return null;
  const prefix = "GraphQL errors: ";
  if (!err.message.startsWith(prefix)) return null;
  try {
    const parsed = JSON.parse(err.message.slice(prefix.length));
    return Array.isArray(parsed) ? parsed : null;
  } catch (e) {
    console.warn("[graphql-errors] failed to parse GraphQL error message", {
      name: e instanceof Error ? e.name : "unknown",
    });
    return null;
  }
}

export function isUnauthenticatedGraphQLError(err: unknown): boolean {
  return parseGqlErrors(err)?.some((e) => e?.extensions?.code === "UNAUTHENTICATED") ?? false;
}

export function isDisplayNameRequiredGraphQLError(err: unknown): boolean {
  return (
    parseGqlErrors(err)?.some((e) => e?.extensions?.code === DISPLAY_NAME_REQUIRED_CODE) ?? false
  );
}

export function isForbiddenGraphQLError(err: unknown): boolean {
  return parseGqlErrors(err)?.some((e) => e?.extensions?.code === "FORBIDDEN") ?? false;
}

export function isBadUserInputGraphQLError(err: unknown): boolean {
  return parseGqlErrors(err)?.some((e) => e?.extensions?.code === "BAD_USER_INPUT") ?? false;
}

// Next.js redirect() throws a control-flow error.
export function redirectIfAuthError(
  err: unknown,
  target: string,
  options?: { forbidden?: boolean },
): void {
  if (isUnauthenticatedGraphQLError(err)) redirect(target);
  if (isDisplayNameRequiredGraphQLError(err)) redirect(ONBOARDING_PATH);
  if (options?.forbidden === true && isForbiddenGraphQLError(err)) redirect(target);
}
