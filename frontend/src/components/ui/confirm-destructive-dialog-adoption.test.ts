/**
 * Only the shared destructive confirmation and the informational browser warning
 * may import the alert-dialog primitive. Scan every production TSX file so new
 * callers cannot bypass the shared confirmation. Interaction and styling are
 * covered by confirm-destructive-dialog.test.tsx.
 */
import { readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";
import { expect, it } from "vitest";

const productionSites = readdirSync("src", { recursive: true, encoding: "utf8" }).filter(
  (path) => path.endsWith(".tsx") && !path.includes(".test."),
);

it("limits direct alert-dialog imports to the shared confirmation and browser warning", () => {
  const importers = productionSites.filter((path) =>
    readFileSync(join("src", path), "utf8").includes("@/components/ui/alert-dialog"),
  );
  expect(importers.sort()).toEqual([
    join("app", "login", "in-app-browser-guard.tsx"),
    join("components", "ui", "confirm-destructive-dialog.tsx"),
  ]);
});
