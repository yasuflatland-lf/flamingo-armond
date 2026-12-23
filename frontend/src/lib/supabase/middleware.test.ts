import fc from "fast-check";
import { NextRequest, NextResponse } from "next/server";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { HtmlCspOptions } from "@/lib/security/csp";
import { updateSession } from "./middleware";

const SUB = "11111111-1111-4111-8111-111111111111";

const mockGetUser = vi.hoisted(() =>
  vi.fn().mockResolvedValue({ data: { user: null }, error: null }),
);

const mockGetClaims = vi.hoisted(() => vi.fn().mockResolvedValue({ data: null, error: null }));

const mockGetSession = vi.hoisted(() =>
  vi.fn().mockResolvedValue({ data: { session: { access_token: "access-token" } }, error: null }),
);

vi.mock("@supabase/ssr", () => ({
  createServerClient: vi.fn().mockReturnValue({
    auth: { getUser: mockGetUser, getClaims: mockGetClaims, getSession: mockGetSession },
  }),
}));

const mockBuildHtmlCsp = vi.hoisted(() => vi.fn<(opts: HtmlCspOptions) => string>());

vi.mock("@/lib/security/csp", async (importOriginal) => {
  const mod = await importOriginal<typeof import("@/lib/security/csp")>();
  mockBuildHtmlCsp.mockImplementation(mod.buildHtmlCsp);
  return { ...mod, buildHtmlCsp: mockBuildHtmlCsp };
});

function makeRequest(url = "http://localhost/", cookies: Record<string, string> = {}) {
  const req = new NextRequest(new URL(url));
  for (const [name, value] of Object.entries(cookies)) {
    req.cookies.set(name, value);
  }
  return req;
}

function stubSupabaseClient() {
  return {
    auth: { getUser: mockGetUser, getClaims: mockGetClaims, getSession: mockGetSession },
    // biome-ignore lint/suspicious/noExplicitAny: test-only stub return
  } as any;
}

function forwardedRequestHeader(response: NextResponse, name: string) {
  return response.headers.get(`x-middleware-request-${name}`);
}

function forwardedRequestHeaderNames(response: NextResponse) {
  return response.headers.get("x-middleware-override-headers")?.split(",") ?? [];
}

function nonceFromPolicy(policy: string) {
  const match = policy.match(/'nonce-([^']+)'/);
  expect(match).not.toBeNull();
  return match?.[1] ?? "";
}

const claimsResult = fc.oneof(
  fc.constant({ kind: "throws" } as const),
  fc.constant({ kind: "empty" } as const),
  fc.record({
    kind: fc.constant("error" as const),
    name: fc.constantFrom("AuthApiError", "AuthSessionMissingError", "AuthError"),
    message: fc.oneof(fc.string(), fc.constant("User from sub claim in JWT does not exist")),
  }),
  fc.record({
    kind: fc.constant("claims" as const),
    email: fc.option(fc.emailAddress(), { nil: undefined }),
    role: fc.constantFrom(undefined, "admin", "Admin", "ADMIN", " admin", "user"),
  }),
);
const spoof = fc.record(
  {
    "x-auth-status": fc.constantFrom("authenticated", "stale"),
    "x-user-email": fc.constant("spoof@attacker.test"),
    "x-user-is-admin": fc.constantFrom("true", "TRUE"),
  },
  { requiredKeys: [] },
);

describe("updateSession", () => {
  afterEach(() => {
    vi.restoreAllMocks();
    vi.clearAllMocks();
  });

  it("adds an enforcing CSP response header while forwarding a nonce-bearing CSP for Next rendering", async () => {
    const response = await updateSession(makeRequest("http://localhost/dashboard"));

    const cspPolicy = response.headers.get("Content-Security-Policy");
    expect(cspPolicy).toContain("script-src 'self' 'nonce-");
    expect(response.headers.get("Content-Security-Policy-Report-Only")).toBeNull();

    const nonce = nonceFromPolicy(cspPolicy ?? "");
    expect(nonce).toMatch(/^[A-Za-z0-9_-]+$/);
    expect(nonce).not.toMatch(/[<>&]/);

    expect(forwardedRequestHeader(response, "content-security-policy")).toBe(cspPolicy);
    expect(forwardedRequestHeader(response, "x-nonce")).toBe(nonce);
    expect(forwardedRequestHeaderNames(response)).toEqual(
      expect.arrayContaining(["content-security-policy", "x-nonce"]),
    );
  });

  it("generates a different nonce for separate requests", async () => {
    const firstBytes = Uint8Array.from({ length: 18 }, (_, index) => index);
    const secondBytes = Uint8Array.from({ length: 18 }, (_, index) => 17 - index);
    const getRandomValuesSpy = vi.spyOn(globalThis.crypto, "getRandomValues");
    getRandomValuesSpy.mockImplementationOnce((bytes) => {
      if (!(bytes instanceof Uint8Array)) {
        throw new TypeError("expected Uint8Array");
      }

      bytes.set(firstBytes);
      return bytes;
    });
    getRandomValuesSpy.mockImplementationOnce((bytes) => {
      if (!(bytes instanceof Uint8Array)) {
        throw new TypeError("expected Uint8Array");
      }

      bytes.set(secondBytes);
      return bytes;
    });

    const firstResponse = await updateSession(makeRequest("http://localhost/dashboard"));
    const secondResponse = await updateSession(makeRequest("http://localhost/dashboard"));

    const firstNonce = nonceFromPolicy(firstResponse.headers.get("Content-Security-Policy") ?? "");
    const secondNonce = nonceFromPolicy(
      secondResponse.headers.get("Content-Security-Policy") ?? "",
    );

    expect(firstNonce).not.toBe(secondNonce);
  });

  it("preserves nonce propagation when Supabase refreshes cookies", async () => {
    const { createServerClient } = await import("@supabase/ssr");
    vi.mocked(createServerClient).mockImplementationOnce(
      // biome-ignore lint/suspicious/noExplicitAny: test-only cast to drive setAll
      (_url, _key, opts: any) => {
        opts.cookies.setAll([{ name: "sb-auth-token", value: "refreshed", options: {} }]);
        return stubSupabaseClient();
      },
    );

    const response = await updateSession(
      makeRequest("http://localhost/dashboard", { "sb-auth-token": "old" }),
    );

    const cspPolicy = response.headers.get("Content-Security-Policy");
    const nonce = nonceFromPolicy(cspPolicy ?? "");

    expect(response.cookies.get("sb-auth-token")?.value).toBe("refreshed");
    expect(forwardedRequestHeader(response, "content-security-policy")).toBe(cspPolicy);
    expect(forwardedRequestHeader(response, "x-nonce")).toBe(nonce);
    expect(mockGetClaims).toHaveBeenCalledTimes(1);
    expect(mockGetUser).not.toHaveBeenCalled();
  });

  it("handles requests with pre-existing cookies without mutating them unexpectedly", async () => {
    const req = makeRequest("http://localhost/", { "existing-cookie": "stays" });
    const response = await updateSession(req);
    expect(response).toBeInstanceOf(NextResponse);
    expect(response.cookies.get("existing-cookie")).toBeUndefined();
  });

  it("logs console.error when getClaims() returns a non-ignorable error", async () => {
    const consoleErrorSpy = vi.spyOn(console, "error").mockImplementation(() => {});
    mockGetClaims.mockResolvedValueOnce({
      data: null,
      error: { name: "AuthError", message: "network failure" },
    });

    await updateSession(makeRequest());

    expect(consoleErrorSpy).toHaveBeenCalledWith(
      "[supabase/middleware] getClaims() failed:",
      "AuthError",
    );
    consoleErrorSpy.mockRestore();
  });

  it("forwards the anonymous status and logs no error when getClaims() returns AuthSessionMissingError", async () => {
    const consoleErrorSpy = vi.spyOn(console, "error").mockImplementation(() => {});
    mockGetClaims.mockResolvedValueOnce({
      data: null,
      error: { name: "AuthSessionMissingError", message: "missing session" },
    });

    const response = await updateSession(makeRequest());

    expect(forwardedRequestHeader(response, "x-auth-status")).toBe("anonymous");
    expect(consoleErrorSpy).not.toHaveBeenCalled();
    consoleErrorSpy.mockRestore();
  });

  it("omits CSP headers and x-nonce and logs console.error when buildHtmlCsp throws", async () => {
    mockBuildHtmlCsp.mockImplementationOnce(() => {
      throw new Error("invalid supabaseUrl");
    });
    const consoleErrorSpy = vi.spyOn(console, "error").mockImplementation(() => {});

    const response = await updateSession(makeRequest("http://localhost/dashboard"));

    expect(response).toBeInstanceOf(NextResponse);
    expect(response.headers.get("Content-Security-Policy")).toBeNull();
    expect(response.headers.get("Content-Security-Policy-Report-Only")).toBeNull();
    expect(forwardedRequestHeader(response, "content-security-policy")).toBeNull();
    expect(forwardedRequestHeader(response, "x-nonce")).toBeNull();
    expect(consoleErrorSpy).toHaveBeenCalledTimes(1);
    expect(consoleErrorSpy).toHaveBeenCalledWith(
      expect.stringContaining("[supabase/middleware] buildHtmlCsp failed"),
      expect.any(Error),
    );
    expect(mockGetClaims).toHaveBeenCalledTimes(1);
    expect(mockGetUser).not.toHaveBeenCalled();

    consoleErrorSpy.mockRestore();
  });

  it("forwards anonymous identity headers when there is no session", async () => {
    const response = await updateSession(makeRequest());
    expect(forwardedRequestHeader(response, "x-auth-status")).toBe("anonymous");
    expect(forwardedRequestHeader(response, "x-user-email")).toBe("");
    expect(forwardedRequestHeader(response, "x-user-is-admin")).toBe("false");
  });

  it("forwards admin and email only from verified claims, whatever getClaims() returns and whatever identity headers the request carries (property)", async () => {
    vi.spyOn(console, "error").mockImplementation(() => {});
    vi.spyOn(console, "warn").mockImplementation(() => {});

    await fc.assert(
      fc.asyncProperty(claimsResult, spoof, async (result, inbound) => {
        switch (result.kind) {
          case "throws":
            mockGetClaims.mockRejectedValueOnce(new Error("JWT has expired"));
            break;
          case "empty":
            mockGetClaims.mockResolvedValueOnce({ data: null, error: null });
            break;
          case "error":
            mockGetClaims.mockResolvedValueOnce({
              data: null,
              error: { name: result.name, message: result.message },
            });
            break;
          case "claims":
            mockGetClaims.mockResolvedValueOnce({
              data: { claims: { email: result.email, app_metadata: { role: result.role } } },
              error: null,
            });
            break;
        }
        const req = makeRequest();
        for (const [name, value] of Object.entries(inbound)) req.headers.set(name, value);
        const response = await updateSession(req);
        const status = forwardedRequestHeader(response, "x-auth-status");
        expect(["authenticated", "anonymous", "stale", "error"]).toContain(status);
        expect(status === "authenticated").toBe(result.kind === "claims");
        expect(forwardedRequestHeader(response, "x-user-is-admin")).toBe(
          result.kind === "claims" && result.role === "admin" ? "true" : "false",
        );
        expect(forwardedRequestHeader(response, "x-user-email")).toBe(
          result.kind === "claims" ? (result.email ?? "") : "",
        );
        expect(mockGetUser).not.toHaveBeenCalled();
      }),
    );
  });

  it("classifies a stale-session error at the token-refresh boundary", async () => {
    const consoleErrorSpy = vi.spyOn(console, "error").mockImplementation(() => {});
    mockGetClaims.mockResolvedValueOnce({
      data: null,
      error: { name: "AuthApiError", message: "User from sub claim in JWT does not exist" },
    });
    const response = await updateSession(makeRequest());
    expect(forwardedRequestHeader(response, "x-auth-status")).toBe("stale");
    expect(consoleErrorSpy).not.toHaveBeenCalled();
    consoleErrorSpy.mockRestore();
  });

  it("defaults isAdmin false and email empty when getClaims returns a verification error", async () => {
    const consoleErrorSpy = vi.spyOn(console, "error").mockImplementation(() => {});
    mockGetClaims.mockResolvedValueOnce({
      data: null,
      error: { name: "AuthApiError", message: "JWKS fetch failed" },
    });
    const response = await updateSession(makeRequest());
    expect(forwardedRequestHeader(response, "x-auth-status")).toBe("error");
    expect(forwardedRequestHeader(response, "x-user-is-admin")).toBe("false");
    expect(forwardedRequestHeader(response, "x-user-email")).toBe("");
    expect(consoleErrorSpy).toHaveBeenCalled();
    consoleErrorSpy.mockRestore();
  });

  it("does not 500 when getClaims throws; degrades to error status, isAdmin false", async () => {
    const consoleWarnSpy = vi.spyOn(console, "warn").mockImplementation(() => {});
    mockGetClaims.mockRejectedValueOnce(new Error("JWT has expired"));
    const response = await updateSession(makeRequest());
    expect(response).toBeInstanceOf(NextResponse);
    expect(forwardedRequestHeader(response, "x-auth-status")).toBe("error");
    expect(forwardedRequestHeader(response, "x-user-is-admin")).toBe("false");
    expect(consoleWarnSpy).toHaveBeenCalled();
    consoleWarnSpy.mockRestore();
  });
});

describe("updateSession onboarding gate", () => {
  const fetchMock = vi.fn<typeof fetch>();

  beforeEach(() => {
    vi.stubGlobal("fetch", fetchMock);
    mockGetClaims.mockResolvedValue({
      data: { claims: { sub: SUB, email: "u@example.com", app_metadata: {} } },
      error: null,
    });
  });

  afterEach(() => {
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
    vi.clearAllMocks();
    fetchMock.mockReset();
    mockGetClaims.mockResolvedValue({ data: null, error: null });
  });

  function meResponse(displayName: string | null) {
    return {
      ok: true,
      json: async () => ({ data: { me: { id: SUB, displayName } } }),
    } as unknown as Response;
  }

  it("redirects a signed-in user with an empty display name from /cardgroups", async () => {
    fetchMock.mockResolvedValue(meResponse(""));
    const response = await updateSession(makeRequest("http://localhost/cardgroups"));
    expect(response.status).toBe(307);
    expect(response.headers.get("location")).toBe("http://localhost/onboarding");
  });

  it("leaves /onboarding reachable in that state — no redirect loop", async () => {
    fetchMock.mockResolvedValue(meResponse(""));
    const response = await updateSession(makeRequest("http://localhost/onboarding"));
    expect(response.headers.get("location")).toBeNull();
    expect(forwardedRequestHeader(response, "x-auth-status")).toBe("authenticated");
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it("leaves an onboarded user's navigation unchanged and issues the fast-path cookie", async () => {
    fetchMock.mockResolvedValue(meResponse("Alice"));
    const response = await updateSession(makeRequest("http://localhost/cardgroups"));
    expect(response.headers.get("location")).toBeNull();
    expect(forwardedRequestHeader(response, "x-auth-status")).toBe("authenticated");
    const issued = response.cookies.get("fa-onboarded");
    expect(issued?.value).toMatch(/^v1\./);
    expect(issued?.httpOnly).toBe(true);
    expect(issued?.sameSite).toBe("lax");
    expect(issued?.path).toBe("/");
  });

  it("skips the backend lookup on the next request once the cookie is issued", async () => {
    fetchMock.mockResolvedValue(meResponse("Alice"));
    const first = await updateSession(makeRequest("http://localhost/cardgroups"));
    const issued = first.cookies.get("fa-onboarded")?.value ?? "";
    fetchMock.mockClear();

    const second = await updateSession(
      makeRequest("http://localhost/stats", { "fa-onboarded": issued }),
    );
    expect(second.headers.get("location")).toBeNull();
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it("drops the hint cookie on the redirect so a cleared display name re-gates", async () => {
    fetchMock.mockResolvedValue(meResponse(""));
    const response = await updateSession(
      makeRequest("http://localhost/cardgroups", { "fa-onboarded": "stale" }),
    );
    expect(response.cookies.get("fa-onboarded")?.value).toBe("");
  });

  it("drops the hint cookie once the session is gone (sign-out)", async () => {
    mockGetClaims.mockResolvedValue({ data: null, error: null });
    const response = await updateSession(
      makeRequest("http://localhost/cardgroups", { "fa-onboarded": "stale" }),
    );
    expect(response.headers.get("location")).toBeNull();
    expect(response.cookies.get("fa-onboarded")?.value).toBe("");
  });

  it("preserves refreshed auth cookies on the gate redirect", async () => {
    const { createServerClient } = await import("@supabase/ssr");
    vi.mocked(createServerClient).mockImplementationOnce(
      // biome-ignore lint/suspicious/noExplicitAny: test-only cast to drive setAll
      (_url, _key, opts: any) => {
        opts.cookies.setAll([{ name: "sb-auth-token", value: "refreshed", options: {} }]);
        return stubSupabaseClient();
      },
    );
    fetchMock.mockResolvedValue(meResponse(""));
    const response = await updateSession(
      makeRequest("http://localhost/cardgroups", { "sb-auth-token": "old" }),
    );
    expect(response.status).toBe(307);
    expect(response.cookies.get("sb-auth-token")?.value).toBe("refreshed");
  });

  it("does not gate when the verified claims carry no subject", async () => {
    mockGetClaims.mockResolvedValue({
      data: { claims: { email: "u@example.com", app_metadata: {} } },
      error: null,
    });
    const response = await updateSession(makeRequest("http://localhost/cardgroups"));
    expect(response.headers.get("location")).toBeNull();
    expect(fetchMock).not.toHaveBeenCalled();
  });
});
