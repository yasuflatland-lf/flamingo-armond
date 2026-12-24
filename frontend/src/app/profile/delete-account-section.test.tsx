// @vitest-environment happy-dom

import { CombinedGraphQLErrors } from "@apollo/client/errors";
import { MockedProvider } from "@apollo/client/testing/react";
import { fireEvent, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import fc from "fast-check";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { DeleteMyAccountDocument } from "@/generated/graphql";
import { renderWithIntl } from "@/test/render-with-intl";

const mockReplace = vi.fn();
const mockRefresh = vi.fn();
vi.mock("next/navigation", () => ({
  useRouter: () => ({ replace: mockReplace, refresh: mockRefresh }),
}));

const mockSignOut = vi.fn();
vi.mock("@/lib/supabase/client", () => ({
  createSupabaseBrowserClient: () => ({
    auth: { signOut: () => mockSignOut() },
  }),
}));

import { DeleteAccountSection } from "./delete-account-section";

const CONFIRM_PHRASE = "delete my account";

function makeCodedError(code: string): CombinedGraphQLErrors {
  return new CombinedGraphQLErrors({
    errors: [{ message: "transport", extensions: { code } }],
  });
}

function successMock() {
  return {
    request: { query: DeleteMyAccountDocument },
    result: { data: { deleteMyAccount: true } },
  };
}

function errorMock(code: string) {
  return {
    request: { query: DeleteMyAccountDocument },
    error: makeCodedError(code),
  };
}

function renderSection(mocks: React.ComponentProps<typeof MockedProvider>["mocks"] = []) {
  renderWithIntl(
    <MockedProvider mocks={mocks}>
      <DeleteAccountSection />
    </MockedProvider>,
  );
}

beforeEach(() => {
  mockReplace.mockReset();
  mockRefresh.mockReset();
  mockSignOut.mockReset();
});

afterEach(() => {
  vi.restoreAllMocks();
});

describe("<DeleteAccountSection>", () => {
  it("renders the danger zone with a delete trigger", () => {
    renderSection();
    expect(screen.getByRole("heading", { name: /danger zone/i })).toBeInTheDocument();
    expect(screen.getByTestId("delete-account-trigger")).toBeInTheDocument();
  });

  it("enables the confirm button only for the exact phrase, ignoring outer spaces (property)", async () => {
    const user = userEvent.setup();
    renderSection();

    await user.click(screen.getByTestId("delete-account-trigger"));
    const confirm = screen.getByTestId("delete-account-confirm");
    const input = screen.getByTestId("delete-account-confirm-input");
    expect(confirm).toBeDisabled();

    const spaces = fc.integer({ min: 0, max: 2 }).map((count) => " ".repeat(count));
    const split = fc.integer({ min: 1, max: CONFIRM_PHRASE.length - 1 });
    const prefix = fc.string({ minLength: 1, maxLength: 8 }).filter((s) => s.trim() !== "");

    fc.assert(
      fc.property(spaces, spaces, split, prefix, (leading, trailing, index, prefix) => {
        fireEvent.change(input, { target: { value: leading + CONFIRM_PHRASE + trailing } });
        expect(confirm).toBeEnabled();

        for (const invalid of [
          prefix + CONFIRM_PHRASE,
          CONFIRM_PHRASE.slice(0, index),
          CONFIRM_PHRASE.slice(index),
          CONFIRM_PHRASE.toUpperCase(),
          `${CONFIRM_PHRASE}s`,
          CONFIRM_PHRASE.replace(" ", "  "),
        ]) {
          fireEvent.change(input, { target: { value: invalid } });
          expect(confirm).toBeDisabled();
        }
      }),
    );
  });

  it("on success signs out and redirects to /login", async () => {
    const user = userEvent.setup();
    mockSignOut.mockResolvedValue({ error: null });
    renderSection([successMock()]);

    await user.click(screen.getByTestId("delete-account-trigger"));
    await user.type(screen.getByTestId("delete-account-confirm-input"), CONFIRM_PHRASE);
    await user.click(screen.getByTestId("delete-account-confirm"));

    await waitFor(() => {
      expect(mockReplace).toHaveBeenCalledWith("/login");
    });
    expect(mockSignOut).toHaveBeenCalledTimes(1);
    expect(mockRefresh).toHaveBeenCalledTimes(1);
  });

  it("still redirects when signOut fails (non-fatal) without leaking the error message", async () => {
    const user = userEvent.setup();
    mockSignOut.mockResolvedValue({
      error: Object.assign(new Error("network"), { name: "AuthApiError" }),
    });
    const warnSpy = vi.spyOn(console, "warn").mockImplementation(() => {});
    renderSection([successMock()]);

    await user.click(screen.getByTestId("delete-account-trigger"));
    await user.type(screen.getByTestId("delete-account-confirm-input"), CONFIRM_PHRASE);
    await user.click(screen.getByTestId("delete-account-confirm"));

    await waitFor(() => {
      expect(mockReplace).toHaveBeenCalledWith("/login");
    });
    expect(warnSpy).toHaveBeenCalledWith(
      expect.stringContaining("signOut after deleteMyAccount failed"),
      expect.objectContaining({ name: "AuthApiError" }),
    );
    expect(warnSpy).not.toHaveBeenCalledWith(
      expect.anything(),
      expect.objectContaining({ message: expect.anything() }),
    );
  });

  it("shows the last-admin copy and does not redirect on FORBIDDEN", async () => {
    const user = userEvent.setup();
    const warnSpy = vi.spyOn(console, "warn").mockImplementation(() => {});
    renderSection([errorMock("FORBIDDEN")]);

    await user.click(screen.getByTestId("delete-account-trigger"));
    await user.type(screen.getByTestId("delete-account-confirm-input"), CONFIRM_PHRASE);
    await user.click(screen.getByTestId("delete-account-confirm"));

    await waitFor(() => {
      expect(screen.getByTestId("delete-account-error")).toHaveTextContent(/last admin/i);
    });
    expect(mockReplace).not.toHaveBeenCalled();
    expect(mockSignOut).not.toHaveBeenCalled();
    expect(warnSpy).toHaveBeenCalledWith(
      "[profile] deleteMyAccount rejected",
      expect.objectContaining({ codes: ["FORBIDDEN"] }),
    );
  });

  it("shows the session-expired copy and does not redirect on UNAUTHENTICATED", async () => {
    const user = userEvent.setup();
    const warnSpy = vi.spyOn(console, "warn").mockImplementation(() => {});
    renderSection([errorMock("UNAUTHENTICATED")]);

    await user.click(screen.getByTestId("delete-account-trigger"));
    await user.type(screen.getByTestId("delete-account-confirm-input"), CONFIRM_PHRASE);
    await user.click(screen.getByTestId("delete-account-confirm"));

    await waitFor(() => {
      expect(screen.getByTestId("delete-account-error")).toHaveTextContent(/session has expired/i);
    });
    expect(mockReplace).not.toHaveBeenCalled();
    expect(mockSignOut).not.toHaveBeenCalled();
    expect(warnSpy).toHaveBeenCalledWith(
      "[profile] deleteMyAccount rejected",
      expect.objectContaining({ codes: ["UNAUTHENTICATED"] }),
    );
  });
});
