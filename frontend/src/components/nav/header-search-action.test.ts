import fc from "fast-check";
import { describe, expect, it } from "vitest";
import { resolveHeaderCreateAction } from "./header-create-action";
import { shouldShowHeaderSearch } from "./header-search-action";

describe("shouldShowHeaderSearch", () => {
  it("returns true on filterable list routes", () => {
    expect(shouldShowHeaderSearch("/cardgroups")).toBe(true);
    expect(shouldShowHeaderSearch("/catalog")).toBe(true);
    expect(shouldShowHeaderSearch("/admin/masters")).toBe(true);
    expect(shouldShowHeaderSearch("/admin/users")).toBe(true);
  });

  it("shows the search action wherever the deck add menu is shown (property)", () => {
    const editPath = fc
      .tuple(
        fc.constantFrom("/cardgroups", "/admin/masters"),
        fc.stringMatching(/^[A-Za-z0-9-]{1,12}$/),
        fc.constantFrom("", "/"),
      )
      .map(([base, id, suffix]) => `${base}/${id}/edit${suffix}`);
    const arbitraryPath = fc
      .array(fc.stringMatching(/^[A-Za-z0-9%-]{0,8}$/), { maxLength: 4 })
      .map((segments) => `/${segments.join("/")}`);

    fc.assert(
      fc.property(editPath, (path) => {
        expect(resolveHeaderCreateAction(path)?.kind).toBe("deck-add-menu");
        expect(shouldShowHeaderSearch(path)).toBe(true);
      }),
    );
    fc.assert(
      fc.property(arbitraryPath, (path) => {
        if (resolveHeaderCreateAction(path)?.kind === "deck-add-menu") {
          expect(shouldShowHeaderSearch(path)).toBe(true);
        }
      }),
    );
  });

  it("returns true on the catalog deck-detail route", () => {
    expect(shouldShowHeaderSearch("/catalog/abc")).toBe(true);
    expect(shouldShowHeaderSearch("/catalog/abc/")).toBe(true);
  });

  it("returns false on non-filterable routes", () => {
    expect(shouldShowHeaderSearch("/")).toBe(false);
    expect(shouldShowHeaderSearch("/learn/123")).toBe(false);
  });

  it("returns false on the detail (non-edit) routes", () => {
    expect(shouldShowHeaderSearch("/cardgroups/abc")).toBe(false);
    expect(shouldShowHeaderSearch("/admin/masters/abc")).toBe(false);
  });
});
