import fc from "fast-check";
import { describe, expect, it } from "vitest";
import {
  adminMasterEditPath,
  cardgroupEditPath,
  catalogDeckPath,
  learnPath,
  newCardgroupPath,
  newCardPath,
  RETURN_TO_PARAM,
  withCardgroupParam,
} from "./routes";

const text = fc.string({ unit: "binary" });

describe("route builders", () => {
  it.each([
    [cardgroupEditPath, "/cardgroups/", "/edit"],
    [learnPath, "/learn/", ""],
    [catalogDeckPath, "/catalog/", ""],
    [adminMasterEditPath, "/admin/masters/", "/edit"],
  ] as const)("encodes one ID segment in %s", (build, prefix, suffix) => {
    expect(build("a/b %")).toBe(`${prefix}a%2Fb%20%25${suffix}`);
    fc.assert(
      fc.property(text, (id) => {
        const path = build(id);
        const segment = path.slice(prefix.length, path.length - suffix.length);
        expect(decodeURIComponent(segment)).toBe(id);
      }),
    );
  });

  it("builds creation links with optional parameters in order", () => {
    expect(newCardgroupPath()).toBe("/cardgroups/new");
    expect(newCardgroupPath({ welcome: false, returnTo: null })).toBe("/cardgroups/new");
    expect(newCardgroupPath({ welcome: true })).toBe("/cardgroups/new?welcome=1");
    expect(newCardgroupPath({ welcome: true, returnTo: "/cards/new" })).toBe(
      "/cardgroups/new?welcome=1&returnTo=%2Fcards%2Fnew",
    );
    expect(newCardPath()).toBe("/cards/new");
    expect(newCardPath({ cardgroupId: null, returnTo: null })).toBe("/cards/new");
    expect(newCardPath({ cardgroupId: "a/b", returnTo: "/learn/a%2Fb" })).toBe(
      "/cards/new?cardgroup=a%2Fb&returnTo=%2Flearn%2Fa%252Fb",
    );
  });

  it("preserves the return destination as a query value", () => {
    fc.assert(
      fc.property(text, (returnTo) => {
        expect(
          new URL(newCardPath({ returnTo }), "http://x").searchParams.get(RETURN_TO_PARAM),
        ).toBe(returnTo);
      }),
    );
  });

  it.each([
    ["/foo", "/foo?cardgroup=a%2Fb"],
    ["/foo?bar=1", "/foo?bar=1&cardgroup=a%2Fb"],
    ["/foo#frag?x", "/foo?cardgroup=a%2Fb#frag?x"],
  ])("appends the cardgroup to %s", (path, expected) => {
    expect(withCardgroupParam(path, "a/b")).toBe(expected);
    fc.assert(
      fc.property(text, (id) => {
        expect(
          new URL(withCardgroupParam(path, id), "http://x").searchParams.get("cardgroup"),
        ).toBe(id);
      }),
    );
  });

  it("replaces every cardgroup already in the path and keeps the rest (property)", () => {
    fc.assert(
      fc.property(
        fc.constantFrom(
          "/x?cardgroup=old#h",
          "/x?a=1&cardgroup=old&cardgroup=older",
          "/x",
          "/x?a=b?c#f?y",
        ),
        text,
        (path, id) => {
          const original = new URL(path, "http://x");
          const result = new URL(withCardgroupParam(path, id), "http://x");
          expect(result.searchParams.getAll("cardgroup")).toEqual([id]);
          expect(result.pathname).toBe(original.pathname);
          expect(result.hash).toBe(original.hash);
          expect(result.searchParams.get("a")).toBe(original.searchParams.get("a"));
        },
      ),
    );
  });
});
