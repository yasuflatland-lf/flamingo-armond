// Sparse UI and RSC unit coverage would slow mutation testing and produce many low-value survivors.

/** @type {import('@stryker-mutator/api/core').PartialStrykerOptions} */
const config = {
  $schema: "./node_modules/@stryker-mutator/core/schema/stryker-schema.json",
  packageManager: "pnpm",
  testRunner: "vitest",
  // Under pnpm, Stryker's default plugin glob cannot find the runner from the isolated core package.
  plugins: ["@stryker-mutator/vitest-runner"],
  vitest: {
    configFile: "vitest.stryker.config.ts",
  },
  // perTest is the fastest analysis mode the Vitest runner supports.
  coverageAnalysis: "perTest",
  mutate: [
    "src/lib/**/*.{ts,tsx}",
    "!src/lib/**/*.test.{ts,tsx}",
    "src/features/cards/{card-mutation-outcomes,use-add-card-sheet,use-card-sheet-form,use-duplicate-overwrite,use-entity-card-add,use-entity-card-mutations}.ts",
    "src/features/cardgroups/quota.ts",
    "src/features/learn/{learn-day,ratio}.ts",
  ],
  reporters: ["html", "clear-text", "progress"],
  htmlReporter: {
    fileName: "reports/mutation/index.html",
  },
  thresholds: {
    high: 80,
    low: 60,
    break: null,
  },
  incremental: true,
  incrementalFile: "reports/mutation/stryker-incremental.json",
};

export default config;
