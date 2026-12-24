// fetchingRef prevents duplicate requests in the same tick.

import { globSync, readFileSync } from "node:fs";
import { join } from "node:path";
import { describe, expect, it } from "vitest";

const ioOwningSites = [
  {
    name: "connection pagination hook",
    sourcePath: "src/lib/pagination/use-connection-pagination.ts",
  },
];

const migratedSites = [
  {
    name: "searchable connection hook",
    sourcePath: "src/lib/pagination/use-searchable-connection.ts",
  },
];
const searchableConnectionSites = [
  {
    name: "master cards connection hook",
    sourcePath: "src/app/admin/masters/[id]/edit/cards/use-master-cards-connection.ts",
  },
  {
    name: "cards connection hook",
    sourcePath: "src/app/cardgroups/[id]/edit/cards/use-cards-connection.ts",
  },
  {
    name: "catalog cards connection hook",
    sourcePath: "src/app/catalog/[id]/use-catalog-cards-connection.ts",
  },
  {
    name: "cardgroups listing",
    sourcePath: "src/app/cardgroups/cardgroups-client.tsx",
  },
  {
    name: "master catalog connection hook",
    sourcePath: "src/features/catalog/use-master-catalog-connection.ts",
  },
  {
    name: "admin masters listing",
    sourcePath: "src/app/admin/masters/admin-masters-client.tsx",
  },
  {
    name: "admin users listing",
    sourcePath: "src/app/admin/users/admin-users-client.tsx",
  },
];

function readSource(sourcePath: string): string {
  return readFileSync(join(process.cwd(), sourcePath), "utf8");
}

describe("pagination ref-triplet removal regression rule", () => {
  it.each(ioOwningSites)(
    "$name: uses useEffectEvent and does not contain deprecated endCursorRef/hasNextPageRef/searchQueryRef identifiers",
    ({ sourcePath }) => {
      const source = readSource(sourcePath);

      // useEffectEvent prevents the observer from capturing stale pagination state.
      expect(source).toContain("useEffectEvent");

      expect(source).not.toMatch(/\b(endCursorRef|hasNextPageRef|searchQueryRef)\b/);
    },
  );
});

describe("pagination shared-hook extraction regression rule", () => {
  it("only the connection pagination hook creates an IntersectionObserver, exactly once", () => {
    const productionSources = globSync("**/*.{ts,tsx}", {
      cwd: join(process.cwd(), "src"),
      exclude: ["**/*.test.ts", "**/*.test.tsx", "generated/**"],
    }).sort();
    const observerSites: string[] = [];
    for (const file of productionSources) {
      const source = readSource(join("src", file));
      expect(source, file).not.toMatch(/\b(endCursorRef|hasNextPageRef|searchQueryRef)\b/);
      for (const _ of source.matchAll(/\bnew\s+IntersectionObserver\b/g)) {
        observerSites.push(file);
      }
    }
    expect(observerSites).toEqual(["lib/pagination/use-connection-pagination.ts"]);
  });

  it.each([
    ...migratedSites.map((site) => ({ ...site, hook: "useConnectionPagination" })),
    ...searchableConnectionSites.map((site) => ({ ...site, hook: "useSearchableConnection" })),
  ])(
    "$name: consumes $hook and carries no inline IntersectionObserver IO loop",
    ({ sourcePath, hook }) => {
      const source = readSource(sourcePath);

      expect(source).toContain(hook);

      expect(source).not.toContain("new IntersectionObserver");
      expect(source).not.toContain("useEffectEvent");
      expect(source).not.toMatch(/\b(endCursorRef|hasNextPageRef|searchQueryRef)\b/);
    },
  );
});
