import { CombinedGraphQLErrors } from "@apollo/client/errors";
import fc from "fast-check";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { runTypedMutation, type TypedMutationSpec } from "./run-typed-mutation";

type Payload = { __typename: string };
type Outcome = { status: "success" } | { status: "unexpected" };

const spec: TypedMutationSpec<Payload, Outcome> = {
  scope: "useExample",
  op: "createExample",
  extra: { id: "e-1" },
  run: async () => ({ payload: { __typename: "ExampleSuccess" } }),
  onPayload: (payload) =>
    payload.__typename === "ExampleSuccess" ? { status: "success" } : undefined,
  unexpected: { status: "unexpected" },
};

describe("runTypedMutation", () => {
  beforeEach(() => {
    vi.spyOn(console, "warn").mockImplementation(() => {});
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("returns the outcome onPayload produces and does not log", async () => {
    const result = await runTypedMutation({
      ...spec,
      run: async () => ({ payload: { __typename: "ExampleSuccess" }, error: new Error() }),
    });
    expect(result).toEqual({ status: "success" });
    expect(console.warn).not.toHaveBeenCalled();
  });

  it("awaits an async onPayload", async () => {
    const result = await runTypedMutation({
      ...spec,
      onPayload: async (payload) => spec.onPayload(payload),
    });
    expect(result).toEqual({ status: "success" });
    expect(console.warn).not.toHaveBeenCalled();
  });

  it("logs the scoped unexpected-payload line with extra and typename, then returns the unexpected outcome", async () => {
    const result = await runTypedMutation({
      ...spec,
      run: async () => ({ payload: { __typename: "UnknownResult" } }),
    });
    expect(console.warn).toHaveBeenCalledWith("[useExample] unexpected createExample payload", {
      id: "e-1",
      typename: "UnknownResult",
    });
    expect(result).toBe(spec.unexpected);
  });

  it("treats a null payload without an error as unexpected with typename null", async () => {
    const onPayload = vi.fn(spec.onPayload);
    const result = await runTypedMutation({
      ...spec,
      run: async () => ({ payload: null }),
      onPayload,
    });
    expect(onPayload).not.toHaveBeenCalled();
    expect(console.warn).toHaveBeenCalledWith("[useExample] unexpected createExample payload", {
      id: "e-1",
      typename: null,
    });
    expect(result).toBe(spec.unexpected);
  });

  it("classifies a returned error like a thrown one", async () => {
    const codes = fc.constantFrom(
      "FORBIDDEN",
      "UNAUTHENTICATED",
      "INTERNAL",
      "BAD_USER_INPUT",
      undefined,
    );
    await fc.assert(
      fc.asyncProperty(codes, fc.string(), async (code, message) => {
        const error = code
          ? new CombinedGraphQLErrors({ errors: [{ message, extensions: { code } }] })
          : new Error(message);
        const returned = await runTypedMutation({
          ...spec,
          run: async () => ({ payload: null, error }),
        });
        const thrown = await runTypedMutation({
          ...spec,
          run: async () => {
            throw error;
          },
        });
        expect(returned).toEqual(thrown);
        expect(returned).toEqual(
          code === "FORBIDDEN" || code === "UNAUTHENTICATED"
            ? { status: "auth", kind: code.toLowerCase() }
            : { status: "rejected" },
        );
      }),
    );
  });

  it("classifies an exception thrown by onPayload", async () => {
    const result = await runTypedMutation({
      ...spec,
      onPayload: async () => {
        throw new CombinedGraphQLErrors({
          errors: [{ message: "Denied", extensions: { code: "FORBIDDEN" } }],
        });
      },
    });
    expect(result).toEqual({ status: "auth", kind: "forbidden" });
    expect(console.warn).not.toHaveBeenCalled();
  });

  it("never logs the error message", async () => {
    await fc.assert(
      fc.asyncProperty(fc.string(), async (message) => {
        const warn = vi.mocked(console.warn);
        warn.mockClear();
        await runTypedMutation({
          ...spec,
          run: async () => {
            throw new Error(message);
          },
        });
        expect(warn.mock.calls).toEqual([
          ["[useExample] createExample rejected", { id: "e-1", name: "Error", codes: [] }],
        ]);
      }),
    );
  });
});
