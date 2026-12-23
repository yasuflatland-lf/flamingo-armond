// Leave seeds unset to explore new inputs on every run, and use FC_SEED to reproduce failures.
import fc from "fast-check";

export function resolveFastCheckParameters(rawSeed: string | undefined): {
  numRuns: number;
  seed?: number;
} {
  const raw = rawSeed?.trim();
  if (!raw) {
    return { numRuns: 100 };
  }
  const seed = Number(raw);
  if (!Number.isSafeInteger(seed)) {
    throw new Error(`FC_SEED must be an integer, got ${JSON.stringify(rawSeed)}`);
  }
  return { numRuns: 100, seed };
}

fc.configureGlobal(resolveFastCheckParameters(process.env.FC_SEED));
