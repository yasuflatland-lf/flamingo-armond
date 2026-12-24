// @vitest-environment happy-dom
import { render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";

// Next.js throws on redirect to abort server rendering.
const REDIRECT_PREFIX = "REDIRECT:";

vi.mock("next/navigation", () => ({
  redirect: vi.fn((path: string) => {
    throw new Error(`${REDIRECT_PREFIX}${path}`);
  }),
}));

vi.mock("next/headers", () => ({
  headers: vi.fn(async () => new Headers({ "x-auth-status": "authenticated" })),
}));

vi.mock("@/lib/apollo/server", () => ({
  gqlFetch: vi.fn(),
}));

import { headers } from "next/headers";
import { redirect } from "next/navigation";
import { gqlFetch } from "@/lib/apollo/server";
import AdminLayout from "./layout";

function makeAdminLayoutData(roleNames: string[]) {
  return {
    me: {
      id: "u-1",
      roles: roleNames.map((name, i) => ({ id: `r-${i}`, name })),
    },
  };
}

let consoleErrorSpy: ReturnType<typeof vi.spyOn>;

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(headers).mockResolvedValue(new Headers({ "x-auth-status": "authenticated" }));
  consoleErrorSpy = vi.spyOn(console, "error").mockImplementation(() => {});
});

afterEach(() => {
  vi.restoreAllMocks();
});

describe("AdminLayout — Step 1: x-auth-status gate", () => {
  test("anonymous (x-auth-status: anonymous) → redirect /, gqlFetch not called", async () => {
    vi.mocked(headers).mockResolvedValueOnce(new Headers({ "x-auth-status": "anonymous" }));

    await expect(AdminLayout({ children: null })).rejects.toThrow(`${REDIRECT_PREFIX}/`);

    expect(redirect).toHaveBeenCalledWith("/");
    expect(gqlFetch).not.toHaveBeenCalled();
  });
});

describe("AdminLayout — Step 2: GraphQL role check", () => {
  test("UNAUTHENTICATED from gqlFetch → redirect /", async () => {
    vi.mocked(gqlFetch).mockRejectedValueOnce(
      new Error(
        'GraphQL errors: [{"message":"Unauthenticated","extensions":{"code":"UNAUTHENTICATED"}}]',
      ),
    );

    await expect(AdminLayout({ children: null })).rejects.toThrow(`${REDIRECT_PREFIX}/`);

    expect(redirect).toHaveBeenCalledWith("/");
  });

  test("FORBIDDEN from gqlFetch → redirect /", async () => {
    vi.mocked(gqlFetch).mockRejectedValueOnce(
      new Error('GraphQL errors: [{"message":"Forbidden","extensions":{"code":"FORBIDDEN"}}]'),
    );

    await expect(AdminLayout({ children: null })).rejects.toThrow(`${REDIRECT_PREFIX}/`);

    expect(redirect).toHaveBeenCalledWith("/");
  });

  test("non-auth gqlFetch error → rethrows (propagates to error boundary)", async () => {
    const networkErr = new Error("Network unreachable");
    vi.mocked(gqlFetch).mockRejectedValueOnce(networkErr);

    await expect(AdminLayout({ children: null })).rejects.toBe(networkErr);

    expect(redirect).not.toHaveBeenCalled();
    // Error messages may contain PII.
    expect(consoleErrorSpy).toHaveBeenCalledWith(
      "[admin-layout] gqlFetch failed:",
      expect.objectContaining({ name: expect.any(String) }),
    );
    expect(consoleErrorSpy).not.toHaveBeenCalledWith(
      expect.anything(),
      expect.objectContaining({ message: expect.anything() }),
    );
  });

  test("non-Error rejection value → rethrows, logs name 'unknown'", async () => {
    vi.mocked(gqlFetch).mockRejectedValueOnce("plain string failure" as never);

    await expect(AdminLayout({ children: null })).rejects.toBe("plain string failure");

    expect(redirect).not.toHaveBeenCalled();
    expect(consoleErrorSpy).toHaveBeenCalledWith(
      "[admin-layout] gqlFetch failed:",
      expect.objectContaining({ name: "unknown" }),
    );
  });

  test("authenticated user without admin role → redirect /", async () => {
    vi.mocked(gqlFetch).mockResolvedValueOnce(makeAdminLayoutData(["viewer"]) as never);

    await expect(AdminLayout({ children: null })).rejects.toThrow(`${REDIRECT_PREFIX}/`);

    expect(redirect).toHaveBeenCalledWith("/");
  });

  test("authenticated user with zero roles → redirect /", async () => {
    vi.mocked(gqlFetch).mockResolvedValueOnce(makeAdminLayoutData([]) as never);

    await expect(AdminLayout({ children: null })).rejects.toThrow(`${REDIRECT_PREFIX}/`);

    expect(redirect).toHaveBeenCalledWith("/");
  });

  test("me is null (no roles) → redirect /", async () => {
    vi.mocked(gqlFetch).mockResolvedValueOnce({ me: null } as never);

    await expect(AdminLayout({ children: null })).rejects.toThrow(`${REDIRECT_PREFIX}/`);

    expect(redirect).toHaveBeenCalledWith("/");
  });

  test.each([{ roles: ["admin"] }, { roles: ["viewer", "admin", "editor"] }])(
    "roles $roles → renders children",
    async ({ roles }) => {
      vi.mocked(gqlFetch).mockResolvedValueOnce(makeAdminLayoutData(roles) as never);

      const result = await AdminLayout({ children: <span data-testid="child" /> });
      render(result);

      expect(redirect).not.toHaveBeenCalled();
      expect(screen.getByTestId("child")).toBeInTheDocument();
    },
  );
});
