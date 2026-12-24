// @vitest-environment happy-dom
import { renderHook } from "@testing-library/react";
import fc from "fast-check";
import { describe, expect, it } from "vitest";
import { useSheetTargetLoading } from "./use-sheet-target-loading";

const queryFields = {
  called: fc.boolean(),
  variablesId: fc.constantFrom(undefined, "a", "b", "7", 7),
  loading: fc.boolean(),
};
const input = fc.record({
  id: fc.option(fc.constantFrom("a", "b", "7"), { nil: null }),
  ...queryFields,
});
const openInput = fc.record({
  id: fc.constantFrom("a", "b", "7"),
  ...queryFields,
});

type Input = typeof input extends fc.Arbitrary<infer T> ? T : never;

function readTarget({ id, called, variablesId, loading }: Input) {
  const query = {
    called,
    variables: variablesId === undefined ? undefined : { id: variablesId },
    loading,
  };
  const { result, unmount } = renderHook(() => useSheetTargetLoading(id, query));
  const target = result.current;
  unmount();
  return target;
}

describe("useSheetTargetLoading", () => {
  it("a closed sheet never matches and mirrors the query loading flag (property)", () => {
    fc.assert(
      fc.property(input, (value) => {
        fc.pre(value.id === null);
        expect(readTarget(value)).toEqual({ matchesSheet: false, loading: value.loading });
      }),
    );
  });

  it("matchesSheet is true only for a string variable id identical to the open sheet id (property)", () => {
    fc.assert(
      fc.property(openInput, (value) => {
        const { id, variablesId } = value;
        expect(readTarget(value).matchesSheet).toBe(
          typeof variablesId === "string" && variablesId === id,
        );
      }),
    );
  });

  it("an open sheet stops loading only after a settled query for the same id (property)", () => {
    fc.assert(
      fc.property(openInput, (value) => {
        const { id, called, loading, variablesId } = value;
        const matchesSheet = typeof variablesId === "string" && variablesId === id;
        const settled = called && !loading && matchesSheet;
        expect(readTarget(value).loading).toBe(!settled);
      }),
    );
  });

  it("uses strict equality: a numeric variable id does not match a string sheet id", () => {
    // Generated query variables allow both string and numeric ids.
    const { result } = renderHook(() =>
      useSheetTargetLoading("7", { called: true, variables: { id: 7 }, loading: false }),
    );

    expect(result.current).toEqual({ matchesSheet: false, loading: true });
  });
});
