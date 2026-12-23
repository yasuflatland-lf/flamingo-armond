import { mergeConfig } from "vitest/config";
import vitestConfig from "./vitest.config";

// Keep property inputs consistent between baseline and mutant runs for stable Stryker verdicts.
export default mergeConfig(vitestConfig, {
  test: {
    env: {
      FC_SEED: "20260928",
    },
  },
});
