// @vitest-environment happy-dom
import { render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

// Next.js aborts server rendering by throwing on redirect.
vi.mock("next/navigation", () => ({
  redirect: vi.fn((url: string) => {
    throw new Error(`REDIRECT:${url}`);
  }),
}));

vi.mock("next/headers", () => ({
  headers: vi.fn(async () => new Headers({ "x-auth-status": "anonymous" })),
}));

// Avoid loading the Supabase browser client.
vi.mock("./login-button", () => ({
  LoginButton: () => <button type="button">Sign in</button>,
}));

// This test has no NextIntlClient provider for useTranslations.
vi.mock("./in-app-browser-guard", () => ({
  InAppBrowserGuard: () => null,
}));

// The assertions depend on the English copy and rendered Terms and Privacy links.
vi.mock("next-intl/server", () => ({
  getTranslations: vi.fn(async (namespace: "Login") =>
    createTranslator({ locale: "en", messages: enMessages, namespace }),
  ),
  getLocale: vi.fn(async () => "en"),
}));

import { headers } from "next/headers";
import { redirect } from "next/navigation";
import { createTranslator } from "next-intl";
import enMessages from "../../../messages/en.json";
import LoginPage from "./page";

describe("LoginPage", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    // An invalid session skips headers(), so a queued mock could leak into the next test.
    vi.mocked(headers).mockReset();
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  // A locally valid token rejected by the backend could cause a redirect loop between / and /login.
  it("authenticated user: redirects to /auth/verify-session", async () => {
    vi.mocked(headers).mockResolvedValueOnce(new Headers({ "x-auth-status": "authenticated" }));

    await expect(LoginPage({ searchParams: Promise.resolve({}) })).rejects.toThrow(
      /^REDIRECT:\/auth\/verify-session$/,
    );
  });

  it("authenticated user with reason=session_invalid: renders the login form (no redirect)", async () => {
    vi.mocked(headers).mockResolvedValueOnce(new Headers({ "x-auth-status": "authenticated" }));

    const jsx = await LoginPage({ searchParams: Promise.resolve({ reason: "session_invalid" }) });
    render(jsx);

    expect(redirect).not.toHaveBeenCalled();
    expect(screen.getByRole("heading", { level: 1, name: /sign in/i })).toBeInTheDocument();
    expect(screen.getByTestId("login-session-invalid").textContent).toBe(
      enMessages.Login.sessionInvalid,
    );
    // The notice describes a state rather than announcing a failure.
    expect(screen.getByRole("status")).toHaveAttribute("data-testid", "login-session-invalid");
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it("anonymous user with reason=session_invalid: renders the session-invalid notice", async () => {
    const jsx = await LoginPage({ searchParams: Promise.resolve({ reason: "session_invalid" }) });
    render(jsx);

    expect(redirect).not.toHaveBeenCalled();
    expect(screen.getByRole("heading", { level: 1, name: /sign in/i })).toBeInTheDocument();
    expect(screen.getByTestId("login-session-invalid").textContent).toBe(
      enMessages.Login.sessionInvalid,
    );
  });

  it("unknown reason value: authenticated user is still redirected", async () => {
    vi.mocked(headers).mockResolvedValueOnce(new Headers({ "x-auth-status": "authenticated" }));

    await expect(LoginPage({ searchParams: Promise.resolve({ reason: "other" }) })).rejects.toThrow(
      /^REDIRECT:\/auth\/verify-session$/,
    );
  });

  it("no reason: session-invalid notice is absent", async () => {
    const jsx = await LoginPage({ searchParams: Promise.resolve({}) });
    render(jsx);

    expect(screen.queryByTestId("login-session-invalid")).toBeNull();
  });

  it("stale session: renders the Sign in heading (no redirect)", async () => {
    vi.mocked(headers).mockResolvedValueOnce(new Headers({ "x-auth-status": "stale" }));

    const jsx = await LoginPage({ searchParams: Promise.resolve({}) });
    render(jsx);

    expect(screen.getByRole("heading", { level: 1, name: /sign in/i })).toBeInTheDocument();
  });

  it("error status: renders the Sign in heading (no redirect)", async () => {
    vi.mocked(headers).mockResolvedValueOnce(new Headers({ "x-auth-status": "error" }));

    const jsx = await LoginPage({ searchParams: Promise.resolve({}) });
    render(jsx);

    expect(screen.getByRole("heading", { level: 1, name: /sign in/i })).toBeInTheDocument();
  });

  describe("split-screen layout (anonymous user)", () => {
    let container: HTMLElement;

    beforeEach(async () => {
      const jsx = await LoginPage({ searchParams: Promise.resolve({}) });
      ({ container } = render(jsx));
    });

    it("brand panel shows flamingo logo and app name", () => {
      const brandPanel = container.querySelector("[data-testid='brand-panel']");
      expect(brandPanel).toBeInTheDocument();
      expect(brandPanel?.querySelector("[aria-label='Flamingo']")).toBeInTheDocument();
      expect(brandPanel?.textContent).toContain("Flamingo Armond");
    });

    it("brand panel does not contain an email address (PII)", () => {
      const brandPanel = container.querySelector("[data-testid='brand-panel']");
      expect(brandPanel?.textContent).not.toMatch(/@/);
    });

    it("form column renders OAuth button, Terms link, and Privacy link", () => {
      expect(screen.getByRole("button", { name: /sign in/i })).toBeInTheDocument();
      expect(screen.getByRole("link", { name: /terms/i })).toHaveAttribute("href", "/terms");
      expect(screen.getByRole("link", { name: /privacy/i })).toHaveAttribute("href", "/privacy");
    });

    it("Sign in heading renders as h1", () => {
      expect(screen.getByRole("heading", { level: 1, name: /sign in/i })).toBeInTheDocument();
    });

    it("main landmark is present for screen reader navigation", () => {
      expect(screen.getByRole("main")).toBeInTheDocument();
    });

    it("mobile brand header shows the app name", () => {
      const mobileBrand = container.querySelector("[data-testid='form-brand-header']");
      expect(mobileBrand).toBeInTheDocument();
      expect(mobileBrand?.textContent).toContain("Flamingo Armond");
    });

    it("sub-copy explaining OAuth-first-time semantics is rendered under h1", () => {
      expect(screen.getByText(/sign in with your google account to continue/i)).toBeInTheDocument();
      expect(screen.getByText(/an account is created on first sign-in/i)).toBeInTheDocument();
    });

    it("brand panel comes before the form column in DOM order (left-side placement)", () => {
      const grid = container.querySelector("[data-testid='login-grid']");
      const brandPanel = container.querySelector("[data-testid='brand-panel']");
      expect(grid).toBeInTheDocument();
      expect(brandPanel).toBeInTheDocument();
      const children = Array.from(grid?.children ?? []);
      const formIndex = children.findIndex(
        (el) => el.querySelector("[data-testid='form-brand-header']") !== null,
      );
      const brandIndex = children.indexOf(brandPanel as Element);
      expect(brandIndex).not.toBe(-1);
      expect(brandIndex).toBe(0);
      expect(formIndex).toBe(1);
    });
  });

  it("error banner has role='alert' so screen readers announce sign-in failure", async () => {
    const jsx = await LoginPage({ searchParams: Promise.resolve({ error: "access_denied" }) });
    render(jsx);

    expect(screen.getByRole("alert")).toHaveTextContent(/sign-in failed: access_denied/i);
  });

  it("no error param: role='alert' element is not present", async () => {
    const jsx = await LoginPage({ searchParams: Promise.resolve({}) });
    render(jsx);

    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
  });
});
