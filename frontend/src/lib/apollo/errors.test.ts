import { CombinedGraphQLErrors } from "@apollo/client/errors";
import fc from "fast-check";
import { afterEach, describe, expect, it, vi } from "vitest";
import {
  classifyAndLogAuthOutcome,
  classifyMutationAuthError,
  classifyQueryError,
  getBackendErrorBanner,
  getBackendFieldErrors,
  isHandledFieldError,
  mutationAuthBanner,
} from "./errors";

type BackendError = { message: string; extensions?: Record<string, unknown> };

function makeCombinedError(errors: BackendError[]): CombinedGraphQLErrors {
  return new CombinedGraphQLErrors({ errors });
}

const NETWORK_MESSAGE = "Could not reach the server. Please try again.";

// Favor field errors and repeated INTERNAL codes so priority and overwrite rules get exercised.
const graphQLErrorArb: fc.Arbitrary<BackendError> = fc.record({
  message: fc.string({ maxLength: 12 }),
  extensions: fc.option(
    fc.record({
      code: fc.oneof(
        { weight: 3, arbitrary: fc.constant("BAD_USER_INPUT") },
        fc.constant("INTERNAL"),
        fc.constantFrom("UNAUTHENTICATED", "FORBIDDEN"),
        fc.constantFrom("CANCELLED", "UNKNOWN", undefined, 500),
      ),
      field: fc.constantFrom("name", "front", "bio", "", undefined, 1),
    }),
    { nil: undefined },
  ),
});
const graphQLErrorsArb = fc.array(graphQLErrorArb, { minLength: 1, maxLength: 4 });

function isFieldError(
  error: BackendError,
): error is BackendError & { extensions: { code: "BAD_USER_INPUT"; field: string } } {
  const { code, field } = error.extensions ?? {};
  return code === "BAD_USER_INPUT" && typeof field === "string" && field.length > 0;
}

describe("backend error laws (property)", () => {
  it("isHandledFieldError is true only when every error is a BAD_USER_INPUT for a listed field", () => {
    fc.assert(
      fc.property(
        graphQLErrorsArb,
        fc.subarray(["name", "front", "bio", "back", ""]),
        (errors, fields) => {
          const expected = errors.every((error) =>
            fields.some(
              (field) =>
                error.extensions?.code === "BAD_USER_INPUT" && error.extensions?.field === field,
            ),
          );
          expect(isHandledFieldError(makeCombinedError(errors), fields)).toBe(expected);
        },
      ),
    );
  });

  it("maps each field-level BAD_USER_INPUT to its field and nothing else", () => {
    fc.assert(
      fc.property(graphQLErrorsArb, (errors) => {
        const expected = Object.fromEntries(
          errors.filter(isFieldError).map(({ extensions, message }) => [extensions.field, message]),
        );
        expect(getBackendFieldErrors(makeCombinedError(errors))).toEqual(expected);
      }),
    );
  });

  it("picks the banner by priority: INTERNAL, then UNAUTHENTICATED, then the first non-field error", () => {
    fc.assert(
      fc.property(graphQLErrorsArb, (errors) => {
        const internal = errors.find((e) => e.extensions?.code === "INTERNAL");
        const expired = errors.some((e) => e.extensions?.code === "UNAUTHENTICATED");
        const expected =
          internal?.message ??
          (expired
            ? "Your session expired. Please sign in again."
            : errors.find((e) => !isFieldError(e))?.message);
        expect(getBackendErrorBanner(makeCombinedError(errors))).toBe(expected);
      }),
    );
  });

  it("gives queries and mutations the kind of the first auth error", () => {
    fc.assert(
      fc.property(graphQLErrorsArb, (errors) => {
        const auth = errors
          .map((e) => e.extensions?.code)
          .find((code) => code === "FORBIDDEN" || code === "UNAUTHENTICATED");
        const err = makeCombinedError(errors);
        expect(classifyMutationAuthError(err)).toBe(auth?.toLowerCase() ?? "other");
        expect(classifyQueryError(err)?.kind).toBe(auth?.toLowerCase() ?? "banner");
      }),
    );
  });
});

describe("errors that are not GraphQL responses", () => {
  it("isHandledFieldError is false for a network failure and for an empty error list", () => {
    expect(isHandledFieldError(new Error("Network failure"), ["front"])).toBe(false);
    expect(isHandledFieldError(makeCombinedError([]), ["front"])).toBe(false);
  });

  it.each([null, undefined])("handles %s", (err) => {
    expect(getBackendFieldErrors(err)).toEqual({});
    expect(getBackendErrorBanner(err)).toBeUndefined();
    expect(classifyMutationAuthError(err)).toBe("other");
    expect(classifyQueryError(err)).toBeNull();
  });

  it("handles a network failure", () => {
    const err = new Error("Network failure");
    expect(getBackendFieldErrors(err)).toEqual({});
    expect(getBackendErrorBanner(err)).toBe(NETWORK_MESSAGE);
    expect(classifyMutationAuthError(err)).toBe("other");
    expect(classifyQueryError(err)).toEqual({ kind: "banner", message: NETWORK_MESSAGE });
  });
});

describe("mutationAuthBanner", () => {
  const copy = {
    forbidden: "You do not have permission.",
    unauthenticated: "Your session expired.",
    fallback: "Something went wrong.",
  };

  it("returns the forbidden copy for a FORBIDDEN error", () => {
    const err = makeCombinedError([{ message: "Forbidden", extensions: { code: "FORBIDDEN" } }]);
    expect(mutationAuthBanner(err, copy)).toBe(copy.forbidden);
  });

  it("returns the unauthenticated copy for an UNAUTHENTICATED error", () => {
    const err = makeCombinedError([
      { message: "Not authenticated", extensions: { code: "UNAUTHENTICATED" } },
    ]);
    expect(mutationAuthBanner(err, copy)).toBe(copy.unauthenticated);
  });

  it("returns the fallback copy for any other GraphQL error", () => {
    const err = makeCombinedError([
      { message: "Invalid input", extensions: { code: "BAD_USER_INPUT" } },
    ]);
    expect(mutationAuthBanner(err, copy)).toBe(copy.fallback);
  });

  it("returns the fallback copy for a network error", () => {
    expect(mutationAuthBanner(new Error("Network request failed"), copy)).toBe(copy.fallback);
  });
});

describe("classifyAndLogAuthOutcome", () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("returns an auth outcome with kind forbidden for a FORBIDDEN error without warning", () => {
    const warn = vi.spyOn(console, "warn").mockImplementation(() => {});
    const err = makeCombinedError([{ message: "Forbidden", extensions: { code: "FORBIDDEN" } }]);
    expect(classifyAndLogAuthOutcome(err, "useScope", "doThing")).toEqual({
      status: "auth",
      kind: "forbidden",
    });
    expect(warn).not.toHaveBeenCalled();
  });

  it("returns an auth outcome with kind unauthenticated for an UNAUTHENTICATED error without warning", () => {
    const warn = vi.spyOn(console, "warn").mockImplementation(() => {});
    const err = makeCombinedError([
      { message: "Not authenticated", extensions: { code: "UNAUTHENTICATED" } },
    ]);
    expect(classifyAndLogAuthOutcome(err, "useScope", "doThing")).toEqual({
      status: "auth",
      kind: "unauthenticated",
    });
    expect(warn).not.toHaveBeenCalled();
  });

  it("returns a rejected outcome and warns with the scoped prefix for a non-auth GraphQL error", () => {
    const warn = vi.spyOn(console, "warn").mockImplementation(() => {});
    const err = makeCombinedError([
      { message: "Invalid input", extensions: { code: "BAD_USER_INPUT" } },
    ]);
    expect(classifyAndLogAuthOutcome(err, "useScope", "doThing")).toEqual({ status: "rejected" });
    expect(warn).toHaveBeenCalledTimes(1);
    expect(warn).toHaveBeenCalledWith("[useScope] doThing rejected", {
      name: "CombinedGraphQLErrors",
      codes: ["BAD_USER_INPUT"],
    });
  });

  it("returns a rejected outcome and warns with name unknown for a non-Error throw", () => {
    const warn = vi.spyOn(console, "warn").mockImplementation(() => {});
    expect(classifyAndLogAuthOutcome("boom", "useScope", "doThing")).toEqual({
      status: "rejected",
    });
    expect(warn).toHaveBeenCalledWith("[useScope] doThing rejected", {
      name: "unknown",
      codes: [],
    });
  });

  it("merges caller-supplied extra context into the warn payload", () => {
    const warn = vi.spyOn(console, "warn").mockImplementation(() => {});
    const err = new Error("Network request failed");
    expect(
      classifyAndLogAuthOutcome(err, "useMasterMutations", "deleteMaster", { masterId: "m-1" }),
    ).toEqual({ status: "rejected" });
    expect(warn).toHaveBeenCalledWith("[useMasterMutations] deleteMaster rejected", {
      masterId: "m-1",
      name: "Error",
      codes: [],
    });
  });
});
