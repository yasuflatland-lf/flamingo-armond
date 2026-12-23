import { existsSync, statSync } from "node:fs";
import { join } from "node:path";
import { describe, expect, it } from "vitest";
import { repoRoot } from "./repo-root";

describe("repoRoot", () => {
  it("returns the directory that holds pnpm-workspace.yaml", () => {
    expect(existsSync(join(repoRoot(), "pnpm-workspace.yaml"))).toBe(true);
  });

  it("resolves the schema and backend domain directories", () => {
    const root = repoRoot();
    expect(statSync(join(root, "schema")).isDirectory()).toBe(true);
    expect(statSync(join(root, "backend/internal/domain")).isDirectory()).toBe(true);
  });
});
