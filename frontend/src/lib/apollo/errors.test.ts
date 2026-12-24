import { CombinedGraphQLErrors } from "@apollo/client/errors";
import fc from "fast-check";
import { afterEach, describe, expect, it, vi } from "vitest";
import {
  classifyAndLogAuthOutcome,
  classifyBackendError,
  classifyMutationAuthError,
  classifyQueryError,
  getBackendFieldErrors,
  isTargetIdField,
  mutationAuthBanner,
  TARGET_ID_FIELDS,
} from "./errors";

type BackendError = { message: string; extensions?: Record<string, unknown> };

function makeCombinedError(errors: BackendError[]): CombinedGraphQLErrors {
  return new CombinedGraphQLErrors({ errors });
}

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
      field: fc.constantFrom("name", "front", "bio", ...TARGET_ID_FIELDS, "", undefined, 1),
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

describe("target ID fields", () => {
  it("classifies BAD_USER_INPUT on an id field as notFound", () => {
    for (const field of ["id", "cardgroupId"]) {
      const err = makeCombinedError([
        { message: "detail", extensions: { code: "BAD_USER_INPUT", field } },
      ]);
      expect(classifyBackendError(err, ["front", "back"])).toBe("notFound");
    }
  });

  it("does not classify an id field as notFound when the caller lists it in knownFields", () => {
    for (const field of ["id", "cardgroupId"]) {
      const err = makeCombinedError([
        { message: "detail", extensions: { code: "BAD_USER_INPUT", field } },
      ]);
      expect(classifyBackendError(err, [field])).toBeNull();
    }
  });

  it("isTargetIdField is true only for id and cardgroupId", () => {
    expect(TARGET_ID_FIELDS).toEqual(["id", "cardgroupId"]);
    expect(isTargetIdField("id")).toBe(true);
    expect(isTargetIdField("cardgroupId")).toBe(true);
    for (const field of ["", "ids", "cardId", "cardgroupID", "name", "payload"]) {
      expect(isTargetIdField(field)).toBe(false);
    }
  });
});

describe("backend error laws (property)", () => {
  it("ignores BAD_USER_INPUT errors for known fields and returns null when nothing else is left", () => {
    fc.assert(
      fc.property(
        graphQLErrorsArb,
        fc.subarray(["name", "front", "bio", ...TARGET_ID_FIELDS, "back", ""]),
        (errors, fields) => {
          const remaining = errors.filter(
            ({ extensions }) =>
              extensions?.code !== "BAD_USER_INPUT" ||
              !fields.some((field) => field === extensions.field),
          );
          const expected = remaining.length
            ? classifyBackendError(makeCombinedError(remaining))
            : null;
          expect(classifyBackendError(makeCombinedError(errors), fields)).toBe(expected);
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

  it("keeps the priority UNAUTHENTICATED, FORBIDDEN, INTERNAL, CANCELLED, notFound, other whatever the order", () => {
    const priority = [
      { kind: "unauthenticated", extensions: { code: "UNAUTHENTICATED" } },
      { kind: "forbidden", extensions: { code: "FORBIDDEN" } },
      { kind: "internal", extensions: { code: "INTERNAL" } },
      { kind: "cancelled", extensions: { code: "CANCELLED" } },
      { kind: "notFound", extensions: { code: "BAD_USER_INPUT", field: "id" } },
      { kind: "other", extensions: { code: "UNKNOWN" } },
    ];
    fc.assert(
      fc.property(fc.shuffledSubarray(priority, { minLength: 1 }), (order) => {
        const expected = priority.find((entry) => order.includes(entry))?.kind;
        const errors = order.map(({ extensions }) => ({ message: "detail", extensions }));
        expect(classifyBackendError(makeCombinedError(errors))).toBe(expected);
        expect(classifyBackendError(makeCombinedError(errors.reverse()))).toBe(expected);
      }),
    );
  });

  it("classifyQueryError and classifyMutationAuthError agree with classifyBackendError", () => {
    fc.assert(
      fc.property(graphQLErrorsArb, (errors) => {
        const err = makeCombinedError(errors);
        const kind = classifyBackendError(err);
        const auth = kind === "unauthenticated" || kind === "forbidden";
        expect(classifyMutationAuthError(err)).toBe(auth ? kind : "other");
        expect(classifyQueryError(err)).toEqual(auth ? { kind } : { kind: "banner", error: kind });
      }),
    );
  });

  it("classifies an empty error list as other", () => {
    expect(classifyBackendError(makeCombinedError([]))).toBe("other");
  });
});

describe("errors that are not GraphQL responses", () => {
  it.each([null, undefined, false, 0, ""])("handles %s", (err) => {
    expect(getBackendFieldErrors(err)).toEqual({});
    expect(classifyBackendError(err)).toBeNull();
    expect(classifyMutationAuthError(err)).toBe("other");
    expect(classifyQueryError(err)).toBeNull();
  });

  it("classifies a non-GraphQL error as network", () => {
    const err = new Error("Network failure");
    expect(getBackendFieldErrors(err)).toEqual({});
    expect(classifyBackendError(err)).toBe("network");
    expect(classifyMutationAuthError(err)).toBe("other");
    expect(classifyQueryError(err)).toEqual({ kind: "banner", error: "network" });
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
