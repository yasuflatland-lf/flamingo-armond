import { ApolloClient, ApolloLink, gql, InMemoryCache, Observable } from "@apollo/client";
import { describe, expect, it } from "vitest";
import { requestIdLink } from "./request-id-link";

const query = gql`
  query Health {
    health
  }
`;

const UUID_V7_REGEX = /^[0-9a-f]{8}-[0-9a-f]{4}-7[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/;

// Apollo Client v4 requires an ApolloClient instance in the execute context.
function captureContext(): {
  readonly ctx: { headers?: Record<string, string> };
  client: ApolloClient;
} {
  let captured: { headers?: Record<string, string> } = {};

  const terminal = new ApolloLink((op) => {
    captured = op.getContext() as { headers?: Record<string, string> };
    return new Observable((subscriber) => {
      subscriber.next({ data: { health: "ok" } });
      subscriber.complete();
    });
  });

  const link = ApolloLink.from([requestIdLink, terminal]);

  const client = new ApolloClient({
    cache: new InMemoryCache(),
    link,
  });

  return {
    get ctx() {
      return captured;
    },
    client,
  };
}

function runQuery(client: ApolloClient, context: Record<string, unknown> = {}): Promise<void> {
  return new Promise((resolve, reject) => {
    client
      .query({ query, context, fetchPolicy: "no-cache" })
      .then(() => resolve())
      .catch(reject);
  });
}

describe("requestIdLink", () => {
  it("injects X-Request-ID when header is absent", async () => {
    const spy = captureContext();
    await runQuery(spy.client);

    const requestId = spy.ctx.headers?.["X-Request-ID"];
    expect(requestId).toBeDefined();
    expect(requestId).toMatch(UUID_V7_REGEX);
  });

  it("replaces an empty X-Request-ID with a fresh id", async () => {
    const spy = captureContext();
    await runQuery(spy.client, { headers: { "X-Request-ID": "" } });

    expect(spy.ctx.headers?.["X-Request-ID"]).toMatch(UUID_V7_REGEX);
  });

  it("preserves X-Request-ID when already set (exact case)", async () => {
    const spy = captureContext();
    await runQuery(spy.client, { headers: { "X-Request-ID": "preset-abc" } });

    expect(spy.ctx.headers?.["X-Request-ID"]).toBe("preset-abc");
  });

  it("does not inject a new X-Request-ID when lowercase x-request-id is already set", async () => {
    const spy = captureContext();
    await runQuery(spy.client, { headers: { "x-request-id": "preset-xyz" } });

    const headers = spy.ctx.headers ?? {};
    const allValues = Object.values(headers);
    expect(allValues).toContain("preset-xyz");
    const freshIds = allValues.filter((v) => typeof v === "string" && UUID_V7_REGEX.test(v));
    expect(freshIds).toHaveLength(0);
  });
});
