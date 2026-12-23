import fc from "fast-check";
import { describe, expect, it } from "vitest";
import { resolveFastCheckParameters } from "./fast-check";

describe("resolveFastCheckParameters", () => {
  it("returns 100 runs and no seed when FC_SEED is unset or blank", () => {
    for (const rawSeed of [undefined, "", "  "]) {
      const result = resolveFastCheckParameters(rawSeed);
      expect(result).toEqual({ numRuns: 100 });
      expect("seed" in result).toBe(false);
    }
  });

  it("returns the integer seed from FC_SEED", () => {
    expect(resolveFastCheckParameters("42")).toEqual({ numRuns: 100, seed: 42 });
    expect(resolveFastCheckParameters(" 7 ")).toEqual({ numRuns: 100, seed: 7 });
    expect(resolveFastCheckParameters("-1819918769")).toEqual({
      numRuns: 100,
      seed: -1819918769,
    });
  });

  it("rejects a seed that is not an integer", () => {
    for (const rawSeed of ["abc", "1.5"]) {
      expect(() => resolveFastCheckParameters(rawSeed)).toThrow(
        new Error(`FC_SEED must be an integer, got ${JSON.stringify(rawSeed)}`),
      );
    }
  });

  it("applies FC_SEED from the environment to the global configuration", () => {
    expect(fc.readConfigureGlobal()).toEqual(resolveFastCheckParameters(process.env.FC_SEED));
  });
});
