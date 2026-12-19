// @vitest-environment node
import fc from "fast-check";
import { assert, describe, expect, it } from "vitest";
import { resolveHeaderCreateAction } from "./header-create-action";

describe("resolveHeaderCreateAction", () => {
  it("offers the create action of each list screen", () => {
    expect(resolveHeaderCreateAction("/cardgroups")).toEqual({
      kind: "cardgroup",
      label: "Add new cardgroup",
      href: "/cardgroups/new",
    });
    expect(resolveHeaderCreateAction("/admin/roles")).toEqual({
      kind: "role",
      label: "Add new role",
    });
    expect(resolveHeaderCreateAction("/admin/masters")).toEqual({
      kind: "master",
      label: "Add new master",
    });
  });

  it("builds the links from the decoded id", () => {
    expect(resolveHeaderCreateAction("/learn/a%2Fb")).toEqual({
      kind: "card-with-group",
      label: "Add new card",
      cardgroupId: "a/b",
      href: "/cards/new?cardgroup=a%2Fb&returnTo=%2Flearn%2Fa%252Fb",
    });
    expect(resolveHeaderCreateAction("/cardgroups/a%2Fb/edit")).toEqual({
      kind: "deck-add-menu",
      deck: { kind: "cardgroup", cardgroupId: "a/b", addCardHref: "/cards/new?cardgroup=a%2Fb" },
    });
  });

  it("gives every deck route back its own id, with or without a trailing slash (property)", () => {
    fc.assert(
      fc.property(fc.string({ unit: "binary", minLength: 1 }), (id) => {
        const encoded = encodeURIComponent(id);
        for (const suffix of ["", "/"]) {
          const learn = resolveHeaderCreateAction(`/learn/${encoded}${suffix}`);
          assert(learn?.kind === "card-with-group");
          expect(learn.cardgroupId).toBe(id);
          const params = new URL(learn.href, "http://localhost").searchParams;
          expect(params.get("cardgroup")).toBe(id);
          expect(params.get("returnTo")).toBe(`/learn/${encoded}`);

          const edit = resolveHeaderCreateAction(`/cardgroups/${encoded}/edit${suffix}`);
          assert(edit?.kind === "deck-add-menu" && edit.deck.kind === "cardgroup");
          expect(edit.deck.cardgroupId).toBe(id);
          const editParams = new URL(edit.deck.addCardHref, "http://localhost").searchParams;
          expect(editParams.get("cardgroup")).toBe(id);

          expect(resolveHeaderCreateAction(`/admin/masters/${encoded}/edit${suffix}`)).toEqual({
            kind: "deck-add-menu",
            deck: { kind: "master", masterId: id },
          });
        }
      }),
    );
  });

  it.each([
    "/",
    "/cards/new",
    "/profile",
    "/admin",
    "/admin/users",
    "/cardgroups/new",
    "/login",
    "/cardgroups/abc",
    "/cardgroups/abc/cards",
    "/learn",
    "/admin/masters/m-1",
    "/cardgroups/%ZZ/edit",
    "/learn/%ZZ",
    "/admin/masters/%ZZ/edit",
  ])("offers nothing on %s", (pathname) => {
    expect(resolveHeaderCreateAction(pathname)).toBeNull();
  });
});
