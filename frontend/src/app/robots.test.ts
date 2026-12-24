import { describe, expect, test } from "vitest";
import robots from "@/app/robots";

describe("robots()", () => {
  const result = robots();

  test.each(["/admin/", "/api/", "/profile/", "/learn/", "/cardgroups/", "/auth/"])(
    "disallows %s from crawlers",
    (path) => {
      const { disallow } = result.rules as { disallow: string[] };
      expect(disallow).toContain(path);
    },
  );

  test("allows the root path", () => {
    const { allow } = result.rules as { allow: string };
    expect(allow).toBe("/");
  });

  test("applies rules to all user agents", () => {
    const { userAgent } = result.rules as { userAgent: string };
    expect(userAgent).toBe("*");
  });

  test("sitemap URL points to /sitemap.xml under the site origin", () => {
    expect(result.sitemap).toMatch(/\/sitemap\.xml$/);
    expect(result.sitemap).toMatch(/^https?:\/\//);
  });
});
