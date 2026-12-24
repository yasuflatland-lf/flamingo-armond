// @vitest-environment happy-dom
import { screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { renderWithIntl } from "@/test/render-with-intl";
import { LoginButton } from "./login-button";

const signInWithOAuth = vi.hoisted(() => vi.fn());

// Importing the component must never reach the real Supabase client.
vi.mock("@/lib/supabase/client", () => ({
  createSupabaseBrowserClient: () => ({ auth: { signInWithOAuth } }),
}));

describe("<LoginButton>", () => {
  afterEach(() => {
    signInWithOAuth.mockReset();
    vi.restoreAllMocks();
  });

  it("renders the localized Google sign-in label", () => {
    renderWithIntl(<LoginButton />);

    expect(screen.getByRole("button", { name: /continue with google/i })).toBeInTheDocument();
  });

  it("starts Google OAuth with the /auth/callback redirect on click", async () => {
    const user = userEvent.setup();
    signInWithOAuth.mockResolvedValue({ error: null });
    renderWithIntl(<LoginButton />);

    await user.click(screen.getByRole("button", { name: /continue with google/i }));

    expect(signInWithOAuth).toHaveBeenCalledTimes(1);
    expect(signInWithOAuth).toHaveBeenCalledWith({
      provider: "google",
      options: { redirectTo: `${window.location.origin}/auth/callback` },
    });
  });

  it("logs the provider message when sign-in fails", async () => {
    const user = userEvent.setup();
    const consoleError = vi.spyOn(console, "error").mockImplementation(() => {});
    signInWithOAuth.mockResolvedValue({ error: { message: "boom" } });
    renderWithIntl(<LoginButton />);

    await user.click(screen.getByRole("button", { name: /continue with google/i }));

    expect(consoleError).toHaveBeenCalledWith("[login] signInWithOAuth failed:", "boom");
  });
});
