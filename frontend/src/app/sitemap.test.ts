import { describe, expect, test } from "vitest";
import sitemap from "@/app/sitemap";

describe("sitemap()", () => {
  const entries = sitemap();

  test("contains exactly two entries: / and /login", () => {
    const paths = entries.map((e) => new URL(e.url).pathname);
    expect(paths).toHaveLength(2);
    expect(paths).toContain("/");
    expect(paths).toContain("/login");
  });

  test("each entry carries lastModified, changeFrequency, and priority", () => {
    for (const entry of entries) {
      expect(entry.lastModified).toBeInstanceOf(Date);
      expect(entry.changeFrequency).toBeDefined();
      expect(entry.priority).toBeTypeOf("number");
    }
  });
});
