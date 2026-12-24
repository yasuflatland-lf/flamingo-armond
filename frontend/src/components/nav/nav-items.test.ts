import { describe, expect, it } from "vitest";
import { ADMIN_NAV_ITEMS, resolveActiveItem } from "./nav-items";

describe("ADMIN_NAV_ITEMS", () => {
  it("includes a Masters entry pointing at /admin/masters", () => {
    const masters = ADMIN_NAV_ITEMS.find((i) => i.href === "/admin/masters");
    expect(masters).toBeDefined();
    expect(masters?.labelKey).toBe("masters");
  });
});

describe("resolveActiveItem", () => {
  it("resolves /stats and its sub-routes to progress", () => {
    expect(resolveActiveItem("/stats")).toBe("progress");
    expect(resolveActiveItem("/stats/anything")).toBe("progress");
  });

  it("keeps the cardgroups (incl. /learn) and catalog resolution", () => {
    expect(resolveActiveItem("/cardgroups")).toBe("cardgroups");
    expect(resolveActiveItem("/learn/abc")).toBe("cardgroups");
    expect(resolveActiveItem("/catalog")).toBe("catalog");
  });

  it("returns null for unrelated routes — the positive allowlist does not over-match", () => {
    expect(resolveActiveItem("/profile")).toBeNull();
    expect(resolveActiveItem("/admin/users")).toBeNull();
  });
});
