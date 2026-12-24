// @vitest-environment happy-dom
import { MockedProvider } from "@apollo/client/testing/react";
import { screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { GraphQLError } from "graphql";
import { describe, expect, it, vi } from "vitest";
import { FormSheet, useFormSheetClose } from "@/components/ui/form-sheet";
import { UpdateProfileDocument } from "@/generated/graphql";
import { renderWithIntl } from "@/test/render-with-intl";
import enMessages from "../../../messages/en.json";
import { ProfileForm } from "./profile-form";

vi.mock("next/navigation", () => ({
  useRouter: () => ({ refresh: vi.fn() }),
}));

function ProfileFormSheetHarness(props: {
  email: string | null;
  initial: { displayName: string; bio: string };
  onSaved?: () => void;
}) {
  const close = useFormSheetClose();

  return (
    <ProfileForm
      email={props.email}
      initial={props.initial}
      onCancel={close}
      onSaved={props.onSaved}
    />
  );
}

function makeMutationMock(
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

describe("<ProfileForm>", () => {
  it("renders defaults", () => {
    renderWithIntl(
      <MockedProvider mocks={[]}>
        <ProfileForm email="alice@example.com" initial={{ displayName: "Alice", bio: "hi" }} />
      </MockedProvider>,
    );

    expect(screen.getByDisplayValue("Alice")).toBeInTheDocument();
    expect(screen.getByDisplayValue("hi")).toBeInTheDocument();
  });

  it("renders email as read-only text and a Change email link", () => {
    renderWithIntl(
      <MockedProvider mocks={[]}>
        <ProfileForm email="alice@example.com" initial={{ displayName: "Alice", bio: "hi" }} />
      </MockedProvider>,
    );

    expect(screen.getByText("alice@example.com")).toBeInTheDocument();
    const changeEmailLink = screen.getByRole("link", { name: /change email/i });
    expect(changeEmailLink).toHaveAttribute("href", "/profile/change-email");
  });

  it("Cancel button closes the surrounding FormSheet via useFormSheetClose", async () => {
    const user = userEvent.setup();
    const onOpenChange = vi.fn();

    renderWithIntl(
      <MockedProvider mocks={[]}>
        <FormSheet open onOpenChange={onOpenChange} title="Edit profile" size="md">
          <ProfileFormSheetHarness
            email="alice@example.com"
            initial={{ displayName: "Alice", bio: "hi" }}
          />
        </FormSheet>
      </MockedProvider>,
    );

    await user.click(screen.getByRole("button", { name: /cancel/i }));

    expect(onOpenChange).toHaveBeenCalledWith(false);
  });

  it("renders fallback text when email is null", () => {
    renderWithIntl(
      <MockedProvider mocks={[]}>
        <ProfileForm email={null} initial={{ displayName: "Alice", bio: "hi" }} />
      </MockedProvider>,
    );

    expect(screen.getByText("No email on this account")).toBeInTheDocument();
  });

  it("displayName empty triggers Zod error before submit", async () => {
    const user = userEvent.setup();

    renderWithIntl(
      <MockedProvider mocks={[]}>
        <ProfileForm email="alice@example.com" initial={{ displayName: "Alice", bio: "" }} />
      </MockedProvider>,
    );

    const displayNameInput = screen.getByLabelText(/display name/i);
    await user.clear(displayNameInput);
    await user.tab();

    await waitFor(() => {
      expect(screen.getByText(enMessages.Validation.required)).toBeInTheDocument();
    });
  });

  it("displayName 51 graphemes triggers Zod error", async () => {
    const user = userEvent.setup();

    renderWithIntl(
      <MockedProvider mocks={[]}>
        <ProfileForm email="alice@example.com" initial={{ displayName: "", bio: "" }} />
      </MockedProvider>,
    );

    // ASCII keeps the grapheme count stable in CI.
    const longName = "a".repeat(51);
    const displayNameInput = screen.getByLabelText(/display name/i);
    await user.click(displayNameInput);
    // Pasting avoids per-keystroke debounce flakiness.
    await user.paste(longName);
    await user.tab();

    await waitFor(() => {
      expect(
        screen.getByText(enMessages.Validation.tooLong.replace("{max}", "50")),
      ).toBeInTheDocument();
    });
  });

  it("bio over 500 triggers Zod error", async () => {
    const user = userEvent.setup();

    renderWithIntl(
      <MockedProvider mocks={[]}>
        <ProfileForm email="alice@example.com" initial={{ displayName: "Alice", bio: "" }} />
      </MockedProvider>,
    );

    const longBio = "b".repeat(501);
    const bioTextarea = screen.getByLabelText(/^bio$/i);
    await user.click(bioTextarea);
    await user.paste(longBio);
    await user.tab();

    await waitFor(() => {
      expect(
        screen.getByText(enMessages.Validation.tooLong.replace("{max}", "500")),
      ).toBeInTheDocument();
    });
  });

  it("Clear bio button sets bio to empty and includes it in submit", async () => {
    const user = userEvent.setup();
    const mutationCalled = vi.fn();

    const mocks = [makeMutationMock({ input: { displayName: "Alice", bio: "" } }, mutationCalled)];

    renderWithIntl(
      <MockedProvider mocks={mocks}>
        <ProfileForm email="alice@example.com" initial={{ displayName: "Alice", bio: "hi" }} />
      </MockedProvider>,
    );

    const clearBtn = screen.getByRole("button", { name: /clear bio/i });
    await user.click(clearBtn);

    expect(screen.queryByRole("button", { name: /clear bio/i })).not.toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: /save/i }));

    await waitFor(() => {
      expect(mutationCalled).toHaveBeenCalledOnce();
    });
  });

  it("submit posts UpdateProfile mutation with displayName and bio", async () => {
    const user = userEvent.setup();
    const mutationCalled = vi.fn();

    const mocks = [
      makeMutationMock({ input: { displayName: "Alice", bio: "hello" } }, mutationCalled),
    ];

    renderWithIntl(
      <MockedProvider mocks={mocks}>
        <ProfileForm email="alice@example.com" initial={{ displayName: "Alice", bio: "hello" }} />
      </MockedProvider>,
    );

    await user.click(screen.getByRole("button", { name: /save/i }));

    await waitFor(() => {
      expect(mutationCalled).toHaveBeenCalledOnce();
    });
  });

  it("InputValidationError variant is shown under the corresponding field", async () => {
    const user = userEvent.setup();

    const mocks = [
      {
        request: {
          query: UpdateProfileDocument,
          variables: { input: { displayName: "Alice", bio: "hi" } },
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
        <ProfileForm email="alice@example.com" initial={{ displayName: "Alice", bio: "hi" }} />
      </MockedProvider>,
    );

    await user.click(screen.getByRole("button", { name: /save/i }));

    const errorEl = await screen.findByText(enMessages.Validation.rejected);
    expect(screen.queryByText("displayName must be 1-50 characters")).not.toBeInTheDocument();
    expect(errorEl).toBeInTheDocument();
    expect(errorEl.className).toMatch(/text-destructive/);
  });

  it("backend UNAUTHENTICATED error is shown with sign-in prompt", async () => {
    const user = userEvent.setup();

    const mocks = [
      {
        request: {
          query: UpdateProfileDocument,
          variables: { input: { displayName: "Alice", bio: "hi" } },
        },
        result: {
          errors: [
            new GraphQLError("Unauthenticated", {
              extensions: { code: "UNAUTHENTICATED" },
            }),
          ],
        },
      },
    ];

    renderWithIntl(
      <MockedProvider mocks={mocks}>
        <ProfileForm email="alice@example.com" initial={{ displayName: "Alice", bio: "hi" }} />
      </MockedProvider>,
    );

    await user.click(screen.getByRole("button", { name: /save/i }));

    await waitFor(() => {
      expect(screen.getByText(enMessages.Profile.sessionExpired)).toBeInTheDocument();
    });
  });

  it("network error is shown as connectivity banner", async () => {
    const user = userEvent.setup();
    const onSaved = vi.fn();

    const mocks = [
      {
        request: {
          query: UpdateProfileDocument,
          variables: { input: { displayName: "Alice", bio: "hi" } },
        },
        error: new Error("network down"),
      },
    ];

    renderWithIntl(
      <MockedProvider mocks={mocks}>
        <ProfileForm
          email="alice@example.com"
          initial={{ displayName: "Alice", bio: "hi" }}
          onSaved={onSaved}
        />
      </MockedProvider>,
    );

    await user.click(screen.getByRole("button", { name: /save/i }));

    await waitFor(() => {
      expect(screen.getByText(enMessages.Errors.network)).toBeInTheDocument();
    });
    expect(onSaved).not.toHaveBeenCalled();
  });
});
