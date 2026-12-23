// @vitest-environment happy-dom
import { MockedProvider } from "@apollo/client/testing/react";
import { screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { UpdateProfileDocument } from "@/generated/graphql";
import { renderWithIntl } from "@/test/render-with-intl";
import enMessages from "../../../messages/en.json";
import { OnboardingForm } from "./onboarding-form";

const mockPush = vi.fn();

vi.mock("next/navigation", () => ({
  useRouter: () => ({ push: mockPush }),
}));

function makeUpdateProfileMock(
  variables: { input: { displayName: string; bio?: string | null } },
  onCalled?: () => void,
) {
  return {
    request: {
      query: UpdateProfileDocument,
      variables,
    },
    result: () => {
      onCalled?.();
      return {
        data: {
          updateProfile: {
            __typename: "UpdateProfileSuccess" as const,
            user: {
              __typename: "User" as const,
              id: "user-1",
              displayName: variables.input.displayName,
              bio: variables.input.bio ?? null,
              avatarUrl: null,
            },
          },
        },
      };
    },
  };
}

describe("<OnboardingForm>", () => {
  beforeEach(() => {
    mockPush.mockClear();
  });

  it("explains that only the user and administrators can see the display name", () => {
    renderWithIntl(
      <MockedProvider>
        <OnboardingForm />
      </MockedProvider>,
      { locale: "en", messages: enMessages },
    );

    expect(screen.getByText(/Only you and administrators can see it\./)).toBeVisible();
    expect(screen.queryByText(/visible\s+to\s+other\s+users/i)).not.toBeInTheDocument();
  });

  it("empty submit is blocked — validation error displayed", async () => {
    const user = userEvent.setup();
    const mutationCalled = vi.fn();
    const mocks = [makeUpdateProfileMock({ input: { displayName: "" } }, mutationCalled)];

    renderWithIntl(
      <MockedProvider mocks={mocks}>
        <OnboardingForm />
      </MockedProvider>,
    );

    await user.click(screen.getByRole("button", { name: /continue/i }));

    await waitFor(() => {
      expect(screen.getByText(/display name is required/i)).toBeInTheDocument();
    });
    expect(mutationCalled).not.toHaveBeenCalled();
    expect(mockPush).not.toHaveBeenCalled();
  });

  it("valid submit calls UpdateProfile mutation with the typed input", async () => {
    const user = userEvent.setup();
    const mutationCalled = vi.fn();

    const mocks = [makeUpdateProfileMock({ input: { displayName: "Alice" } }, mutationCalled)];

    renderWithIntl(
      <MockedProvider mocks={mocks}>
        <OnboardingForm />
      </MockedProvider>,
    );

    const displayNameInput = screen.getByLabelText(/display name/i);
    await user.click(displayNameInput);
    await user.type(displayNameInput, "Alice");
    await user.click(screen.getByRole("button", { name: /continue/i }));

    await waitFor(() => {
      expect(mutationCalled).toHaveBeenCalledOnce();
    });
  });

  it("onCompleted triggers router.push('/onboarding/start')", async () => {
    const user = userEvent.setup();

    const mocks = [makeUpdateProfileMock({ input: { displayName: "Alice" } })];

    renderWithIntl(
      <MockedProvider mocks={mocks}>
        <OnboardingForm />
      </MockedProvider>,
    );

    const displayNameInput = screen.getByLabelText(/display name/i);
    await user.click(displayNameInput);
    await user.type(displayNameInput, "Alice");
    await user.click(screen.getByRole("button", { name: /continue/i }));

    await waitFor(() => {
      expect(mockPush).toHaveBeenCalledWith("/onboarding/start");
    });
  });

  it("holds the button in the saving state through the success navigation (no flicker back to Continue)", async () => {
    const user = userEvent.setup();

    const mocks = [makeUpdateProfileMock({ input: { displayName: "Alice" } })];

    renderWithIntl(
      <MockedProvider mocks={mocks}>
        <OnboardingForm />
      </MockedProvider>,
    );

    const displayNameInput = screen.getByLabelText(/display name/i);
    await user.click(displayNameInput);
    await user.type(displayNameInput, "Alice");
    await user.click(screen.getByRole("button", { name: /continue/i }));

    await waitFor(() => {
      expect(mockPush).toHaveBeenCalledWith("/onboarding/start");
    });

    // Apollo clears loading before navigation unmounts the form, which can re-enable the button.
    await waitFor(() => {
      expect(screen.getByTestId("onboarding-submit")).toBeDisabled();
    });
    expect(screen.getByTestId("onboarding-submit")).toHaveTextContent(/saving/i);
    expect(screen.queryByRole("button", { name: /continue/i })).not.toBeInTheDocument();
  });

  it("InputValidationError variant surfaces field error in the form", async () => {
    const user = userEvent.setup();

    const mocks = [
      {
        request: {
          query: UpdateProfileDocument,
          variables: { input: { displayName: "Alice" } },
        },
        result: {
          data: {
            updateProfile: {
              __typename: "InputValidationError" as const,
              field: "displayName",
              message: "displayName must be 1-50 characters",
            },
          },
        },
      },
    ];

    renderWithIntl(
      <MockedProvider mocks={mocks}>
        <OnboardingForm />
      </MockedProvider>,
    );

    const displayNameInput = screen.getByLabelText(/display name/i);
    await user.click(displayNameInput);
    await user.type(displayNameInput, "Alice");
    await user.click(screen.getByRole("button", { name: /continue/i }));

    const errorEl = await screen.findByText("displayName must be 1-50 characters");
    expect(errorEl).toBeInTheDocument();
  });

  it("network error surfaces as a banner-level alert (not a field error)", async () => {
    const user = userEvent.setup();

    const mocks = [
      {
        request: {
          query: UpdateProfileDocument,
          variables: { input: { displayName: "Alice" } },
        },
        error: new Error("Network request failed"),
      },
    ];

    renderWithIntl(
      <MockedProvider mocks={mocks}>
        <OnboardingForm />
      </MockedProvider>,
    );

    const displayNameInput = screen.getByLabelText(/display name/i);
    await user.click(displayNameInput);
    await user.type(displayNameInput, "Alice");
    await user.click(screen.getByRole("button", { name: /continue/i }));

    await waitFor(() => {
      const banner = screen.getByRole("alert");
      expect(banner).toBeInTheDocument();
      expect(banner.textContent ?? "").toMatch(/could not reach the server|network/i);
    });
    expect(mockPush).not.toHaveBeenCalled();
  });
});
