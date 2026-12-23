import type { ApolloLink } from "@apollo/client";
import { describe, expect, it } from "vitest";
import { makeClient } from "./client";

// ApolloLink.from wraps the supplied links in plain ApolloLink instances.
function collectSegments(link: ApolloLink): ApolloLink[] {
  if (link.constructor?.name === "ApolloLink" && link.left != null) {
    return [...collectSegments(link.left), ...collectSegments(link.right ?? link.left)];
  }
  return [link];
}

describe("makeClient link chain", () => {
  it("chains requestIdLink -> retryLink -> displayNameRequiredLink -> authLink -> apqLink -> httpLink in order (6 segments)", () => {
    const c = makeClient();
    expect(c.link).toBeDefined();
    // @apollo/client-integration-nextjs prepends two streaming links.
    const links = collectSegments(c.link);
    const names = links.map((l) => l.constructor?.name ?? "");
    expect(names).toContain("SetContextLink");
    expect(names).toContain("RetryLink");
    expect(names).toContain("PersistedQueryLink");
    expect(names).toContain("HttpLink");
    const requestIdIdx = names.indexOf("SetContextLink");
    const authIdx = names.lastIndexOf("SetContextLink");
    expect(requestIdIdx).not.toBe(authIdx);
    const retryIdx = names.indexOf("RetryLink");
    const errorIdx = names.indexOf("ErrorLink");
    const apqIdx = names.indexOf("PersistedQueryLink");
    const httpIdx = names.indexOf("HttpLink");
    expect(requestIdIdx).toBeLessThan(retryIdx);
    expect(retryIdx).toBeLessThan(errorIdx);
    expect(errorIdx).toBeLessThan(authIdx);
    expect(authIdx).toBeLessThan(apqIdx);
    expect(apqIdx).toBeLessThan(httpIdx);
  });
});
