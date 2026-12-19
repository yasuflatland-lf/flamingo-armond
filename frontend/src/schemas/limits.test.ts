import { readFileSync } from "node:fs";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { expect, it } from "vitest";
import { ADMIN_ROLE_NAME, GENERAL_ROLE_NAME } from "@/lib/auth/roles";
import {
  BIO_MAX,
  CARD_TEXT_MAX,
  CARDGROUP_NAME_MAX,
  DESCRIPTION_MAX,
  DISPLAY_NAME_MAX,
  ROLE_NAME_MAX,
} from "./limits";
import { reservedDisplayNames, updateProfileSchema } from "./profile";

const domainDir = resolve(
  dirname(fileURLToPath(import.meta.url)),
  "../../../backend/internal/domain",
);

function domainSource(file: string) {
  return readFileSync(join(domainDir, file), "utf8");
}

it.each([
  ["card_face.go", "CardTextMax", CARD_TEXT_MAX],
  ["cardgroup.go", "CardgroupNameMax", CARDGROUP_NAME_MAX],
  ["description.go", "DescriptionMax", DESCRIPTION_MAX],
  ["display_name.go", "DisplayNameMax", DISPLAY_NAME_MAX],
  ["bio.go", "BioMax", BIO_MAX],
  ["role_name.go", "RoleNameMax", ROLE_NAME_MAX],
] as const)("every frontend limit equals its backend constant (%s, %s)", (file, name, limit) => {
  const declaration = new RegExp(`^const\\s+${name}\\s*=\\s*(\\d+)\\s*$`, "m");
  const match = domainSource(file).match(declaration);
  if (!match) throw new Error(`Missing numeric constant ${name} in ${file}`);
  expect(limit).toBe(Number(match[1]));
});

function backendReservedNames() {
  const entries = domainSource("display_name.go").match(
    /^\s*entries\s*:=\s*\[\]string\s*\{([^}]*)\}/m,
  )?.[1];
  if (!entries) throw new Error("Missing reserved display name entries in display_name.go");
  expect(entries).toContain("AdminRoleName");
  expect(entries).toContain("GeneralRoleName");
  const names = Array.from(entries.matchAll(/"([^"]+)"/g), (match) => match[1]);
  if (!names.length) throw new Error("No reserved display name literals in display_name.go");
  return new Set([...names, ADMIN_ROLE_NAME, GENERAL_ROLE_NAME]);
}

it("every backend reserved display name is rejected with the reserved message", () => {
  for (const displayName of backendReservedNames()) {
    const result = updateProfileSchema.safeParse({ displayName });
    expect(result.error?.issues, displayName).toContainEqual(
      expect.objectContaining({ path: ["displayName"], message: "Display name is reserved" }),
    );
  }
});

it("the reserved set holds nothing the backend does not reserve", () => {
  expect(reservedDisplayNames).toEqual(backendReservedNames());
});
