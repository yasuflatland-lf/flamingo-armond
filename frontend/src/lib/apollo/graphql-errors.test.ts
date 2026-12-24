import { CombinedGraphQLErrors } from "@apollo/client/errors";
import fc from "fast-check";
import { beforeEach, describe, expect, test, vi } from "vitest";

// Next.js redirect() throws, so the mock must reproduce that control flow.
const REDIRECT_PREFIX = "REDIRECT:";

vi.mock("next/navigation", () => ({
  redirect: vi.fn((path: string) => {
    throw new Error(`${REDIRECT_PREFIX}${path}`);
  }),
}));

import { redirect } from "next/navigation";
import {
  isBadUserInputGraphQLError,
  isDisplayNameRequiredGraphQLError,
  isUnauthenticatedGraphQLError,
  liftGraphQLCodes,
  redirectIfAuthError,
} from "./graphql-errors";

const PREFIX = "GraphQL errors: ";

function makeErr(payload: unknown): Error {
  return new Error(PREFIX + JSON.stringify(payload));
}

function makeCombinedError(
  errors: Array<{ message: string; extensions?: Record<string, unknown> }>,
): CombinedGraphQLErrors {
  return new CombinedGraphQLErrors({ errors });
}

describe("liftGraphQLCodes", () => {
  test("returns exactly the string codes in their original order (property)", () => {
    const errorsArb = fc.array(
      fc.record({
        message: fc.constant("m"),
        extensions: fc.option(
          fc.record({
            code: fc.constantFrom(
              "UNAUTHENTICATED",
              "FORBIDDEN",
              "BAD_USER_INPUT",
              "INTERNAL",
              500,
              undefined,
            ),
          }),
          { nil: undefined },
        ),
      }),
      { minLength: 1, maxLength: 4 },
    );
    fc.assert(
      fc.property(errorsArb, (errors) => {
        const codes = errors.map((e) => e.extensions?.code).filter((c) => typeof c === "string");
        expect(liftGraphQLCodes(makeCombinedError(errors))).toEqual(codes);
      }),
    );
  });

  test("returns empty array for a non-CombinedGraphQLErrors (plain) Error", () => {
    expect(liftGraphQLCodes(new Error("network down"))).toEqual([]);
  });

  test("ignores a v3-shaped Error that carries .graphQLErrors but is not a CombinedGraphQLErrors", () => {
    const v3Shaped = Object.assign(new Error("transport"), {
      graphQLErrors: [{ extensions: { code: "FORBIDDEN" } }],
    });
    expect(liftGraphQLCodes(v3Shaped)).toEqual([]);
  });

  test("returns empty array for null / undefined", () => {
    expect(liftGraphQLCodes(null)).toEqual([]);
    expect(liftGraphQLCodes(undefined)).toEqual([]);
  });

  test("returns empty array for a primitive (string / number)", () => {
    expect(liftGraphQLCodes("oops")).toEqual([]);
    expect(liftGraphQLCodes(42)).toEqual([]);
  });
});

const payloadArb = fc.array(
  fc.option(
    fc.record(
      {
        extensions: fc.option(
          fc.record({
            code: fc.constantFrom(
              "UNAUTHENTICATED",
              "DISPLAY_NAME_REQUIRED",
              "FORBIDDEN",
              "BAD_USER_INPUT",
              "INTERNAL",
              500,
            ),
          }),
        ),
      },
      { requiredKeys: [] },
    ),
  ),
  { maxLength: 4 },
);

describe.each([
  ["isUnauthenticatedGraphQLError", isUnauthenticatedGraphQLError, "UNAUTHENTICATED"],
  ["isDisplayNameRequiredGraphQLError", isDisplayNameRequiredGraphQLError, "DISPLAY_NAME_REQUIRED"],
  ["isBadUserInputGraphQLError", isBadUserInputGraphQLError, "BAD_USER_INPUT"],
] as const)("%s", (_, matches, code) => {
  test("matches exactly when one of the errors carries the code (property)", () => {
    fc.assert(
      fc.property(payloadArb, (errors) => {
        const codes = errors.map((e) => e?.extensions?.code);
        expect(matches(makeErr(errors))).toBe(codes.includes(code));
      }),
    );
  });

  const entry = { extensions: { code } };
  test.each([
    ["null", null],
    ["a string", makeErr([entry]).message],
    ["an empty object", {}],
    // Keep the prefix length identical so slicing alone still yields valid JSON.
    ["an Error with another prefix", new Error(`Network errors: ${JSON.stringify([entry])}`)],
    ["a payload that is not an array", makeErr(entry)],
  ])("returns false for %s", (_, err) => {
    expect(matches(err)).toBe(false);
  });
});

test.each([
  ["DISPLAY_NAME_REQUIRED", true],
  ["UNAUTHENTICATED", false],
] as const)("isDisplayNameRequiredGraphQLError checks a single %s error", (code, expected) => {
  expect(isDisplayNameRequiredGraphQLError(makeErr([{ extensions: { code } }]))).toBe(expected);
});

test("a payload that is not JSON is not an auth error and logs only the error name", () => {
  const warn = vi.spyOn(console, "warn").mockImplementation(() => {});
  try {
    expect(isUnauthenticatedGraphQLError(new Error(`${PREFIX}not-json`))).toBe(false);
    expect(warn.mock.calls).toEqual([
      ["[graphql-errors] failed to parse GraphQL error message", { name: "SyntaxError" }],
    ]);
  } finally {
    warn.mockRestore();
  }
});

describe("redirectIfAuthError", () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  test("redirects to the caller's target exactly when the errors carry UNAUTHENTICATED, or FORBIDDEN with the forbidden option set and no DISPLAY_NAME_REQUIRED (property)", () => {
    fc.assert(
      fc.property(
        payloadArb,
        fc.constantFrom(undefined, false, true),
        fc.constantFrom("/login", "/", "/cardgroups"),
        (errors, forbidden, target) => {
          vi.mocked(redirect).mockClear();
          const codes = errors.map((e) => e?.extensions?.code);
          const destination = codes.includes("UNAUTHENTICATED")
            ? target
            : codes.includes("DISPLAY_NAME_REQUIRED")
              ? "/onboarding"
              : forbidden === true && codes.includes("FORBIDDEN")
                ? target
                : undefined;
          const err = makeErr(errors);
          const run = () =>
            forbidden === undefined
              ? redirectIfAuthError(err, target)
              : redirectIfAuthError(err, target, { forbidden });
          if (destination === undefined) {
            expect(run).not.toThrow();
            expect(redirect).not.toHaveBeenCalled();
          } else {
            expect(run).toThrow(`${REDIRECT_PREFIX}${destination}`);
            expect(redirect).toHaveBeenCalledExactlyOnceWith(destination);
          }
        },
      ),
      {
        examples: [
          [[{ extensions: { code: "FORBIDDEN" } }], true, "/"],
          [[{ extensions: { code: "FORBIDDEN" } }], false, "/"],
          [[{ extensions: { code: "FORBIDDEN" } }], undefined, "/login"],
        ],
      },
    );
  });

  test.each(["/login", "/"])(
    "redirects to /onboarding on DISPLAY_NAME_REQUIRED with target %s",
    (target) => {
      const err = makeErr([{ extensions: { code: "DISPLAY_NAME_REQUIRED" } }]);
      expect(() => redirectIfAuthError(err, target)).toThrow("REDIRECT:/onboarding");
      expect(redirect).toHaveBeenCalledWith("/onboarding");
    },
  );

  test("prioritizes DISPLAY_NAME_REQUIRED over FORBIDDEN when forbidden redirects are enabled", () => {
    const err = makeErr([
      { extensions: { code: "FORBIDDEN" } },
      { extensions: { code: "DISPLAY_NAME_REQUIRED" } },
    ]);
    expect(() => redirectIfAuthError(err, "/", { forbidden: true })).toThrow(
      "REDIRECT:/onboarding",
    );
    expect(redirect).toHaveBeenCalledWith("/onboarding");
  });

  test("prioritizes UNAUTHENTICATED over DISPLAY_NAME_REQUIRED", () => {
    const err = makeErr([
      { extensions: { code: "DISPLAY_NAME_REQUIRED" } },
      { extensions: { code: "UNAUTHENTICATED" } },
    ]);
    expect(() => redirectIfAuthError(err, "/login")).toThrow("REDIRECT:/login");
    expect(redirect).toHaveBeenCalledWith("/login");
  });

  test("returns without redirecting for a non-GraphQL (transport) error", () => {
    expect(() => redirectIfAuthError(new Error("network down"), "/login")).not.toThrow();
    expect(redirect).not.toHaveBeenCalled();
  });
});
