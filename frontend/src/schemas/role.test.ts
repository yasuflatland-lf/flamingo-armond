import { describe, expect, it } from "vitest";
import { fieldIssue } from "./field-issue";
import { roleSchema } from "./role";

describe("roleSchema", () => {
  it("trims and lowercases like domain.ParseRoleName", () => {
    const result = roleSchema.safeParse({ name: "  Editor " });
    expect(result.success).toBe(true);
    if (result.success) expect(result.data.name).toBe("editor");
  });

  it("rejects U+0130 before lowercasing", () => {
    const result = roleSchema.safeParse({ name: "ADM\u0130N" });
    expect(result.success).toBe(false);
  });

  it("rejects an empty name after trim", () => {
    const result = roleSchema.safeParse({ name: " \u0085 " });
    expect(result.success).toBe(false);
    if (!result.success) {
      expect(result.error.issues.map((i) => i.message)).toContain(fieldIssue("required"));
    }
  });

  it("rejects a name over 50 characters", () => {
    const result = roleSchema.safeParse({ name: "a".repeat(51) });
    expect(result.error?.issues[0]?.message).toBe(fieldIssue("tooLong", { max: 50 }));
    expect(roleSchema.safeParse({ name: "a".repeat(50) }).success).toBe(true);
  });

  it("rejects characters outside [A-Za-z0-9_-]", () => {
    for (const name of ["a b", "\uFEFFa", "a\0b"]) {
      const result = roleSchema.safeParse({ name });
      expect(result.success).toBe(false);
      if (!result.success) {
        expect(result.error.issues.map((i) => i.message)).toContain(fieldIssue("roleNameChars"));
      }
    }
  });
});
