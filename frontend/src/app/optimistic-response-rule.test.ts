// Apollo does not reliably roll back optimistic cache writes on typed errors.
// See .claude/rules/pagination.md.

import { globSync, readFileSync } from "node:fs";
import { join } from "node:path";
import { describe, expect, it } from "vitest";

const sourceRoot = join(process.cwd(), "src");
const productionSources = globSync("**/*.{ts,tsx}", {
  cwd: sourceRoot,
  exclude: ["**/*.test.ts", "**/*.test.tsx", "generated/**"],
}).sort();

describe("optimistic response rule", () => {
  it("no production source passes the optimisticResponse option", () => {
    const violations = productionSources.filter((file) =>
      /\boptimisticResponse\b/.test(readFileSync(join(sourceRoot, file), "utf8")),
    );
    expect(violations).toEqual([]);
  });

  it("finds the production sources", () => {
    expect(productionSources).toContain("features/cards/use-entity-card-mutations.ts");
  });
});
