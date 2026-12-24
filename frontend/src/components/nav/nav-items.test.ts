import fc from "fast-check";
import { describe, expect, it } from "vitest";
import { ADMIN_NAV_ITEMS, CORE_NAV_ITEMS, resolveActiveItem } from "./nav-items";

describe("ADMIN_NAV_ITEMS", () => {
  it("includes a Masters entry pointing at /admin/masters", () => {
    const masters = ADMIN_NAV_ITEMS.find((i) => i.href === "/admin/masters");
    expect(masters).toBeDefined();
    expect(masters?.labelKey).toBe("masters");
  });
});

describe("resolveActiveItem", () => {
  it("resolves each core nav href and every path under it to that item, but not a longer sibling name (property)", () => {
    fc.assert(
      fc.property(
        fc.constantFrom(...CORE_NAV_ITEMS),
        fc.array(fc.stringMatching(/^[a-z0-9-]{1,8}$/), { maxLength: 3 }),
        fc.stringMatching(/^[a-z0-9]{1,8}$/),
        (item, segments, suffix) => {
          expect(resolveActiveItem(item.href)).toBe(item.labelKey);
          expect(resolveActiveItem([item.href, ...segments].join("/"))).toBe(item.labelKey);
          expect(resolveActiveItem(item.href + suffix)).toBeNull();
        },
      ),
    );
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
