import type { ApolloLink } from "@apollo/client";
import { describe, expect, it } from "vitest";
import { makeClient } from "./client";

// Collect top-level segments of a chain built with ApolloLink.from / concat.
// from([a, b, c]) creates plain ApolloLink glue nodes whose constructor is exactly
// ApolloLink. Recursing only into those nodes (not into named sub-classes like
// HttpLink or PersistedQueryLink) yields the original three segments in order.
function collectSegments(link: ApolloLink): ApolloLink[] {
  if (link.constructor?.name === "ApolloLink" && link.left != null) {
    return [...collectSegments(link.left), ...collectSegments(link.right ?? link.left)];
  }
  return [link];
}

describe("makeClient link chain", () => {
  it("chains requestIdLink -> retryLink -> authLink -> apqLink -> httpLink in order (5 segments)", () => {
    const c = makeClient();
    expect(c.link).toBeDefined();
    // from([requestIdLink, retryLink, authLink, apqLink, httpLink]) wraps segments in plain ApolloLink
    // glue nodes. collectSegments stops at named sub-classes so we recover the
    // original user-supplied links plus any framework-injected wrappers.
    // @apollo/client-integration-nextjs prepends 2 streaming links, so the
    // full segment list is: [ReadFromReadableStreamLink, TeeToReadableStreamLink,
    // SetContextLink(requestId), RetryLink(retry), SetContextLink(auth),
    // PersistedQueryLink(apq), HttpLink(http)].
    const links = collectSegments(c.link);
    const names = links.map((l) => l.constructor?.name ?? "");
    // All five user-supplied link types must be present.
    expect(names).toContain("SetContextLink");
    expect(names).toContain("RetryLink");
    expect(names).toContain("PersistedQueryLink");
    expect(names).toContain("HttpLink");
    // Two SetContextLink instances must exist: requestIdLink and authLink.
    const requestIdIdx = names.indexOf("SetContextLink");
    const authIdx = names.lastIndexOf("SetContextLink");
    expect(requestIdIdx).not.toBe(authIdx); // two distinct SetContextLink instances
    const retryIdx = names.indexOf("RetryLink");
    const apqIdx = names.indexOf("PersistedQueryLink");
    const httpIdx = names.indexOf("HttpLink");
    // Order: requestId -> retry -> auth -> apq -> http.
    expect(requestIdIdx).toBeLessThan(retryIdx);
    expect(retryIdx).toBeLessThan(authIdx);
    expect(authIdx).toBeLessThan(apqIdx);
    expect(apqIdx).toBeLessThan(httpIdx);
  });
});
