// @vitest-environment happy-dom
import { describe, expect, it, vi } from "vitest";

vi.mock("next/navigation", () => ({
  redirect: vi.fn((url: string) => {
    throw new Error(`REDIRECT:${url}`);
  }),
}));

vi.mock("next/headers", () => ({
  headers: vi.fn(async () => new Headers({ "x-auth-status": "authenticated" })),
}));

// The auth gate can be tested without the ApolloProvider required by AdminUsersClient.
vi.mock("./admin-users-client", () => ({
  AdminUsersClient: () => <div data-testid="admin-users-client" />,
}));

import { render, screen } from "@testing-library/react";
import { headers } from "next/headers";
import AdminUsersPage from "./page";

describe("AdminUsersPage — auth gate", () => {
  it("redirects to / when x-auth-status is anonymous", async () => {
    vi.mocked(headers).mockResolvedValueOnce(new Headers({ "x-auth-status": "anonymous" }));

    await expect(AdminUsersPage()).rejects.toThrow("REDIRECT:/");
  });

  it("renders AdminUsersClient when authenticated", async () => {
    const jsx = await AdminUsersPage();
    render(jsx);

    expect(screen.getByTestId("admin-users-client")).toBeInTheDocument();
  });
});
