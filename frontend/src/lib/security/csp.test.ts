import { describe, expect, it } from "vitest";

import { buildHtmlCsp } from "./csp";

describe("buildHtmlCsp", () => {
  it("emits default-src first, each directive once, and no duplicate or empty source", () => {
    const origin = "https://project-ref.supabase.co";
    const policy = buildHtmlCsp({
      nonce: "abc123",
      supabaseUrl: origin,
      speedInsightsOrigin: origin,
      reportUri: "   ",
    });

    const directives = policy.split("; ").map((directive) => directive.split(" "));
    const names = directives.map(([name]) => name);
    expect(names[0]).toBe("default-src");
    expect(new Set(names).size).toBe(names.length);
    expect(names).not.toContain("report-uri");

    for (const [, ...sources] of directives) {
      expect(sources).not.toContain("");
      expect(new Set(sources).size).toBe(sources.length);
    }
  });

  it("injects the nonce and includes the HTML policy directives the app needs", () => {
    const policy = buildHtmlCsp({
      nonce: "abc123",
      supabaseUrl: "https://project-ref.supabase.co",
    });

    expect(policy).toBe(
      [
        "default-src 'self'",
        "base-uri 'self'",
        "object-src 'none'",
        "frame-ancestors 'none'",
        "form-action 'self'",
        "img-src 'self' data: blob: https://lh3.googleusercontent.com",
        "style-src 'self' 'unsafe-inline'",
        "script-src 'self' 'nonce-abc123'",
        "connect-src 'self' https://project-ref.supabase.co wss://project-ref.supabase.co https://vitals.vercel-insights.com",
        "report-uri /api/csp-report",
        "report-to csp-endpoint",
      ].join("; "),
    );
  });

  it("keeps the same-origin /api/graphql path covered by connect-src 'self' and derives the Supabase realtime origin", () => {
    const policy = buildHtmlCsp({
      nonce: "nonce-value",
      supabaseUrl: "https://foo.supabase.co",
      reportTo: "csp-endpoint",
      reportUri: "/api/csp-report",
    });

    expect(policy).toContain(
      "connect-src 'self' https://foo.supabase.co wss://foo.supabase.co https://vitals.vercel-insights.com",
    );
  });

  it("includes reporting directives for the reporting-endpoints rollout", () => {
    const policy = buildHtmlCsp({
      nonce: "nonce-value",
      supabaseUrl: "https://foo.supabase.co",
      reportTo: "csp-endpoint",
      reportUri: "/api/csp-report",
    });

    expect(policy).toContain("report-uri /api/csp-report");
    expect(policy).toContain("report-to csp-endpoint");
  });

  it("omits 'unsafe-eval' from script-src by default (production-safe)", () => {
    const policy = buildHtmlCsp({
      nonce: "abc123",
      supabaseUrl: "https://project-ref.supabase.co",
    });

    expect(policy).toContain("script-src 'self' 'nonce-abc123'");
    expect(policy).not.toContain("'unsafe-eval'");
  });

  it("adds 'unsafe-eval' to script-src when allowUnsafeEval is true (dev only)", () => {
    const policy = buildHtmlCsp({
      nonce: "abc123",
      supabaseUrl: "https://project-ref.supabase.co",
      allowUnsafeEval: true,
    });

    expect(policy).toContain("script-src 'self' 'nonce-abc123' 'unsafe-eval'");
  });

  it("throws when nonce is empty", () => {
    expect(() =>
      buildHtmlCsp({ nonce: "", supabaseUrl: "https://project-ref.supabase.co" }),
    ).toThrow("nonce is required");
  });

  it("throws when nonce is whitespace-only", () => {
    expect(() =>
      buildHtmlCsp({ nonce: "   ", supabaseUrl: "https://project-ref.supabase.co" }),
    ).toThrow("nonce is required");
  });

  it("converts http:// supabaseUrl to ws:// in connect-src", () => {
    const policy = buildHtmlCsp({
      nonce: "abc123",
      supabaseUrl: "http://127.0.0.1:54321",
    });

    expect(policy).toContain("http://127.0.0.1:54321 ws://127.0.0.1:54321");
  });
});
