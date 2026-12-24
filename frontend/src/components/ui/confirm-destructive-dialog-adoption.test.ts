import { readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";
import { expect, it } from "vitest";

const productionSites = readdirSync("src", { recursive: true, encoding: "utf8" }).filter(
  (path) => /\.tsx?$/.test(path) && !path.includes(".test."),
);

it("limits direct alert-dialog imports to the shared confirmation and browser warning", () => {
  const importers = productionSites.filter((path) =>
    /alert-dialog["']/.test(readFileSync(join("src", path), "utf8")),
  );
  expect(importers.sort()).toEqual([
    join("app", "login", "in-app-browser-guard.tsx"),
    join("components", "ui", "alert-dialog.tsx"),
    join("components", "ui", "confirm-destructive-dialog.tsx"),
  ]);
});
