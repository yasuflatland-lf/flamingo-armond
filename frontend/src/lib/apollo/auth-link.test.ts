import { ApolloClient, ApolloLink, execute, gql, InMemoryCache, Observable } from "@apollo/client";
import { afterEach, describe, expect, it, vi } from "vitest";
import { authLink } from "./auth-link";

const mockGetSession = vi.hoisted(() =>
  vi.fn().mockResolvedValue({ data: { session: null }, error: null }),
);

vi.mock("@/lib/supabase/client", () => ({
  createSupabaseBrowserClient: vi.fn().mockReturnValue({
    auth: { getSession: mockGetSession },
  }),
}));

const query = gql`
  query Health {
    health
  }
`;

async function captureHeaders(headers: Record<string, string>) {
  let captured: Record<string, string> | undefined;
  const terminal = new ApolloLink((operation) => {
    captured = operation.getContext().headers as Record<string, string>;
    return new Observable((subscriber) => {
      subscriber.next({});
      subscriber.complete();
    });
  });
  const link = ApolloLink.from([authLink, terminal]);
  const client = new ApolloClient({ cache: new InMemoryCache(), link });

  await new Promise<void>((resolve, reject) => {
    execute(link, { query, context: { headers } }, { client }).subscribe({
      error: reject,
      complete: resolve,
    });
  });
  return captured;
}

describe("authLink", () => {
  afterEach(() => vi.clearAllMocks());

  it("attaches the bearer token and keeps the existing headers", async () => {
    mockGetSession.mockResolvedValueOnce({
      data: { session: { access_token: "tok_abc123" } },
    });

    const headers = await captureHeaders({ "content-type": "application/json" });

    expect(headers).toEqual({
      "content-type": "application/json",
      authorization: "Bearer tok_abc123",
    });
  });

  it("omits authorization when there is no session", async () => {
    mockGetSession.mockResolvedValueOnce({ data: { session: null } });

    const headers = await captureHeaders({});

    expect(headers).toEqual({});
  });

  it("sends the request without authorization when getSession rejects", async () => {
    mockGetSession.mockRejectedValueOnce(new Error("network error"));

    const headers = await captureHeaders({ "x-custom": "keep" });

    expect(headers).toEqual({ "x-custom": "keep" });
  });
});
