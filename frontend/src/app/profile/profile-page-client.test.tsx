// @vitest-environment happy-dom
import { MockedProvider } from "@apollo/client/testing/react";
import { screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { GraphQLError } from "graphql";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { UpdateLearnDisplayModeDocument, UpdateProfileDocument } from "@/generated/graphql";
import { renderWithIntl } from "@/test/render-with-intl";
import { DisplayModeSection } from "./display-mode-section";
import { ProfilePageClient } from "./profile-page-client";

const mockPush = vi.fn();
const mockReplace = vi.fn();
const mockRefresh = vi.fn();
let mockSearchParamsValue = "";

vi.mock("next/navigation", () => ({
  usePathname: () => "/profile",
  useRouter: () => ({
    push: mockPush,
    replace: mockReplace,
    refresh: mockRefresh,
  }),
  useSearchParams: () => new URLSearchParams(mockSearchParamsValue),
}));

beforeEach(() => {
  mockPush.mockReset();
  mockReplace.mockReset();
  mockRefresh.mockReset();
  mockSearchParamsValue = "";
});

function makeUpdateProfileMock(variables: { input: { displayName: string; bio?: string | null } }) {
  return {
    request: {
      query: UpdateProfileDocument,
      variables,
    },
    result: {
      data: {
        updateProfile: {
          __typename: "UpdateProfileSuccess" as const,
          user: {
            __typename: "User" as const,
            id: "user-1",
            displayName: variables.input.displayName,
            bio: variables.input.bio ?? null,
          },
        },
      },
    },
  };
}

function makeUpdateLearnDisplayModeMock(
  mode: "ALWAYS_VISIBLE" | "FLIP_TO_REVEAL",
  onCalled?: () => void,
) {
  return {
    request: {
      query: UpdateLearnDisplayModeDocument,
      variables: { mode },
    },
    result: () => {
      onCalled?.();
      return {
        data: {
          updateLearnDisplayMode: {
            __typename: "User" as const,
            id: "user-1",
            learnDisplayMode: mode,
          },
        },
      };
    },
  };
}

describe("<ProfilePageClient>", () => {
  const initial = { displayName: "Alice", bio: "hello" };

  it("Edit profile button pushes ?edit=self", async () => {
    const user = userEvent.setup();
    mockSearchParamsValue = "";

    renderWithIntl(
      <MockedProvider mocks={[]}>
        <ProfilePageClient
          email="alice@example.com"
          initial={initial}
          displayMode="FLIP_TO_REVEAL"
          newCardRatio={{ numerator: 4, denominator: 5 }}
          isAdmin={false}
        />
      </MockedProvider>,
    );

    const editButton = screen.getByRole("button", { name: /edit profile/i });
    expect(editButton).not.toHaveTextContent(/edit profile/i);

    await user.click(editButton);

    expect(mockPush).toHaveBeenCalledWith("/profile?edit=self", { scroll: false });
  });

  it("renders the Settings section with the language switcher", () => {
    mockSearchParamsValue = "";

    renderWithIntl(
      <MockedProvider mocks={[]}>
        <ProfilePageClient
          email="alice@example.com"
          initial={initial}
          displayMode="FLIP_TO_REVEAL"
          newCardRatio={{ numerator: 4, denominator: 5 }}
          isAdmin={false}
        />
      </MockedProvider>,
    );

    expect(screen.getByRole("heading", { name: /settings/i })).toBeInTheDocument();
    expect(screen.getByRole("combobox", { name: /language/i })).toBeInTheDocument();
  });

  it("renders the new-card-ratio section for admins", () => {
    mockSearchParamsValue = "";

    renderWithIntl(
      <MockedProvider mocks={[]}>
        <ProfilePageClient
          email="alice@example.com"
          initial={initial}
          displayMode="FLIP_TO_REVEAL"
          newCardRatio={{ numerator: 4, denominator: 5 }}
          isAdmin={true}
        />
      </MockedProvider>,
    );

    expect(screen.getByRole("slider", { name: /new card ratio/i })).toBeInTheDocument();
    expect(screen.getByTestId("new-card-ratio-slider")).toBeInTheDocument();
    expect(screen.queryByTestId("new-card-ratio-unavailable")).not.toBeInTheDocument();
  });

  it("shows a banner instead of the slider when the ratio could not be loaded", () => {
    renderWithIntl(
      <MockedProvider mocks={[]}>
        <ProfilePageClient
          email="alice@example.com"
          initial={initial}
          displayMode="FLIP_TO_REVEAL"
          newCardRatio={null}
          isAdmin={true}
        />
      </MockedProvider>,
    );

    expect(screen.queryByRole("slider", { name: /new card ratio/i })).not.toBeInTheDocument();
    expect(screen.getByTestId("new-card-ratio-unavailable")).toHaveTextContent(
      "Something went wrong. Please try again.",
    );
    expect(screen.getByText("Alice")).toBeInTheDocument();
    expect(screen.getByRole("combobox", { name: /language/i })).toBeInTheDocument();
  });

  it("shows neither the slider nor the banner to a non-admin", () => {
    renderWithIntl(
      <MockedProvider mocks={[]}>
        <ProfilePageClient
          email="alice@example.com"
          initial={initial}
          displayMode="FLIP_TO_REVEAL"
          newCardRatio={null}
          isAdmin={false}
        />
      </MockedProvider>,
    );

    expect(screen.queryByRole("slider", { name: /new card ratio/i })).not.toBeInTheDocument();
    expect(screen.queryByTestId("new-card-ratio-unavailable")).not.toBeInTheDocument();
  });

  it("does not render the new-card-ratio section for non-admins", () => {
    mockSearchParamsValue = "";

    renderWithIntl(
      <MockedProvider mocks={[]}>
        <ProfilePageClient
          email="alice@example.com"
          initial={initial}
          displayMode="FLIP_TO_REVEAL"
          newCardRatio={{ numerator: 4, denominator: 5 }}
          isAdmin={false}
        />
      </MockedProvider>,
    );

    expect(screen.queryByRole("slider", { name: /new card ratio/i })).not.toBeInTheDocument();
    expect(screen.queryByTestId("new-card-ratio-slider")).not.toBeInTheDocument();
    expect(screen.queryByTestId("new-card-ratio-unavailable")).not.toBeInTheDocument();
  });

  it("opens the sheet when ?edit=self (singleton sentinel) is present in the query", () => {
    mockSearchParamsValue = "edit=self";

    renderWithIntl(
      <MockedProvider mocks={[]}>
        <ProfilePageClient
          email="alice@example.com"
          initial={initial}
          displayMode="FLIP_TO_REVEAL"
          newCardRatio={{ numerator: 4, denominator: 5 }}
          isAdmin={false}
        />
      </MockedProvider>,
    );

    expect(screen.getByRole("heading", { name: /edit profile/i })).toBeInTheDocument();
  });

  it("successful save closes the sheet, replaces to /profile, and refreshes", async () => {
    const user = userEvent.setup();
    mockSearchParamsValue = "edit=self";
    const mocks = [makeUpdateProfileMock({ input: { displayName: "Alice", bio: "hello" } })];

    renderWithIntl(
      <MockedProvider mocks={mocks}>
        <ProfilePageClient
          email="alice@example.com"
          initial={initial}
          displayMode="FLIP_TO_REVEAL"
          newCardRatio={{ numerator: 4, denominator: 5 }}
          isAdmin={false}
        />
      </MockedProvider>,
    );

    await user.click(screen.getByRole("button", { name: /^save$/i }));

    await waitFor(() => {
      expect(mockReplace).toHaveBeenCalledWith("/profile", { scroll: false });
      expect(mockRefresh).toHaveBeenCalledTimes(1);
    });
  });

  it("Change email closes the sheet URL before navigating to the email-change route", async () => {
    const user = userEvent.setup();
    mockSearchParamsValue = "edit=self";

    renderWithIntl(
      <MockedProvider mocks={[]}>
        <ProfilePageClient
          email="alice@example.com"
          initial={initial}
          displayMode="FLIP_TO_REVEAL"
          newCardRatio={{ numerator: 4, denominator: 5 }}
          isAdmin={false}
        />
      </MockedProvider>,
    );

    await user.click(screen.getByRole("link", { name: /change email/i }));

    expect(mockReplace).toHaveBeenCalledWith("/profile", { scroll: false });
    expect(mockPush).toHaveBeenCalledWith("/profile/change-email");
  });

  it("Change email does not navigate while the profile save is submitting", async () => {
    const user = userEvent.setup();
    mockSearchParamsValue = "edit=self";
    const mocks = [
      {
        request: {
          query: UpdateProfileDocument,
          variables: { input: { displayName: "Alice", bio: "hello" } },
        },
        // On slow CI, a short delay can let handleSaved fire mid-click.
        delay: 30_000,
        result: {
          data: {
            updateProfile: {
              __typename: "UpdateProfileSuccess" as const,
              user: {
                __typename: "User" as const,
                id: "user-1",
                displayName: "Alice",
                bio: "hello",
              },
            },
          },
        },
      },
    ];

    renderWithIntl(
      <MockedProvider mocks={mocks}>
        <ProfilePageClient
          email="alice@example.com"
          initial={initial}
          displayMode="FLIP_TO_REVEAL"
          newCardRatio={{ numerator: 4, denominator: 5 }}
          isAdmin={false}
        />
      </MockedProvider>,
    );

    await user.click(screen.getByRole("button", { name: /^save$/i }));
    await waitFor(() => {
      expect(screen.getByRole("button", { name: /saving/i })).toBeDisabled();
    });

    await user.click(screen.getByRole("link", { name: /change email/i }));

    expect(mockReplace).not.toHaveBeenCalled();
    expect(mockPush).not.toHaveBeenCalledWith("/profile/change-email");
  });

  it("clicking Always visible fires updateLearnDisplayMode with mode ALWAYS_VISIBLE", async () => {
    const user = userEvent.setup();
    mockSearchParamsValue = "";
    const mutationCalled = vi.fn();
    const mocks = [makeUpdateLearnDisplayModeMock("ALWAYS_VISIBLE", mutationCalled)];

    renderWithIntl(
      <MockedProvider mocks={mocks}>
        <ProfilePageClient
          email="alice@example.com"
          initial={initial}
          displayMode="FLIP_TO_REVEAL"
          newCardRatio={{ numerator: 4, denominator: 5 }}
          isAdmin={false}
        />
      </MockedProvider>,
    );

    const flipOption = screen.getByTestId("display-mode-flip-to-reveal");
    expect(flipOption).toHaveAttribute("aria-pressed", "true");

    const alwaysVisibleOption = screen.getByTestId("display-mode-always-visible");
    expect(alwaysVisibleOption).toHaveAttribute("aria-pressed", "false");

    await user.click(alwaysVisibleOption);

    await waitFor(() => {
      expect(mutationCalled).toHaveBeenCalledOnce();
    });
  });
});

describe("<DisplayModeSection> error handling and no-op guard", () => {
  let consoleWarnSpy: ReturnType<typeof vi.spyOn>;

  beforeEach(() => {
    consoleWarnSpy = vi.spyOn(console, "warn").mockImplementation(() => {});
  });

  it("reverts the toggle and shows an inline error when the mutation rejects", async () => {
    const user = userEvent.setup();
    const mocks = [
      {
        request: {
          query: UpdateLearnDisplayModeDocument,
          variables: { mode: "ALWAYS_VISIBLE" },
        },
        result: {
          errors: [new GraphQLError("not signed in", { extensions: { code: "UNAUTHENTICATED" } })],
        },
      },
    ];

    renderWithIntl(
      <MockedProvider mocks={mocks}>
        <DisplayModeSection initialMode="FLIP_TO_REVEAL" />
      </MockedProvider>,
    );

    const flipOption = screen.getByTestId("display-mode-flip-to-reveal");
    const alwaysVisibleOption = screen.getByTestId("display-mode-always-visible");

    expect(flipOption).toHaveAttribute("aria-pressed", "true");
    expect(alwaysVisibleOption).toHaveAttribute("aria-pressed", "false");

    await user.click(alwaysVisibleOption);

    await waitFor(() => {
      expect(flipOption).toHaveAttribute("aria-pressed", "true");
      expect(alwaysVisibleOption).toHaveAttribute("aria-pressed", "false");
    });

    const alert = await screen.findByRole("alert");
    expect(alert).toBe(screen.getByTestId("display-mode-error"));
    expect(alert).toHaveTextContent(/.+/);

    expect(consoleWarnSpy).toHaveBeenCalledWith(
      "[profile] updateLearnDisplayMode rejected",
      expect.objectContaining({ codes: expect.arrayContaining(["UNAUTHENTICATED"]) }),
    );
  });

  it("reverts the toggle and shows the permission-denied error on FORBIDDEN", async () => {
    const user = userEvent.setup();
    const mocks = [
      {
        request: {
          query: UpdateLearnDisplayModeDocument,
          variables: { mode: "ALWAYS_VISIBLE" },
        },
        result: {
          errors: [new GraphQLError("not allowed", { extensions: { code: "FORBIDDEN" } })],
        },
      },
    ];

    renderWithIntl(
      <MockedProvider mocks={mocks}>
        <DisplayModeSection initialMode="FLIP_TO_REVEAL" />
      </MockedProvider>,
    );

    const flipOption = screen.getByTestId("display-mode-flip-to-reveal");
    const alwaysVisibleOption = screen.getByTestId("display-mode-always-visible");

    await user.click(alwaysVisibleOption);

    await waitFor(() => {
      expect(flipOption).toHaveAttribute("aria-pressed", "true");
      expect(alwaysVisibleOption).toHaveAttribute("aria-pressed", "false");
    });

    const alert = await screen.findByRole("alert");
    expect(alert).toBe(screen.getByTestId("display-mode-error"));
    expect(alert).toHaveTextContent(/permission/i);

    expect(consoleWarnSpy).toHaveBeenCalledWith(
      "[profile] updateLearnDisplayMode rejected",
      expect.objectContaining({ codes: expect.arrayContaining(["FORBIDDEN"]) }),
    );
  });

  it("does not fire the mutation when the already-active option is clicked", async () => {
    const user = userEvent.setup();
    const calledFlip = vi.fn();
    const calledAlwaysVisible = vi.fn();
    const mocks = [
      makeUpdateLearnDisplayModeMock("FLIP_TO_REVEAL", calledFlip),
      makeUpdateLearnDisplayModeMock("ALWAYS_VISIBLE", calledAlwaysVisible),
    ];

    renderWithIntl(
      <MockedProvider mocks={mocks}>
        <DisplayModeSection initialMode="FLIP_TO_REVEAL" />
      </MockedProvider>,
    );

    const flipOption = screen.getByTestId("display-mode-flip-to-reveal");
    expect(flipOption).toHaveAttribute("aria-pressed", "true");

    await user.click(flipOption);

    await user.click(screen.getByTestId("display-mode-always-visible"));
    await waitFor(() => expect(calledAlwaysVisible).toHaveBeenCalledTimes(1));
    expect(calledFlip).not.toHaveBeenCalled();
  });
});
