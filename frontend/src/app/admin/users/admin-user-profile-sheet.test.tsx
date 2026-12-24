// @vitest-environment happy-dom

import { CombinedGraphQLErrors } from "@apollo/client/errors";
import { MockedProvider } from "@apollo/client/testing/react";
import { screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { AdminEditUserDocument } from "@/generated/graphql";
import { renderWithIntl } from "@/test/render-with-intl";
import enMessages from "../../../../messages/en.json";
import type { AdminRoleView } from "../roles/queries";
import { AdminUserProfileSheet } from "./admin-user-profile-sheet";
import type { AdminUserProfileView } from "./queries";

const ADMIN_ROLE: AdminRoleView = { id: "r-admin", name: "admin" };
const MOD_ROLE: AdminRoleView = { id: "r-mod", name: "moderator" };

function makeCodedError(code: string): CombinedGraphQLErrors {
  return new CombinedGraphQLErrors({
    errors: [{ message: "transport", extensions: { code } }],
  });
}

function makeUser(overrides: Partial<AdminUserProfileView> = {}): AdminUserProfileView {
  return {
    id: "u-1",
    version: 41,
    displayName: "Alice",
    bio: "bio text",
    avatarUrl: null,
    roles: [ADMIN_ROLE],
    ...overrides,
  };
}

const USER_WITHOUT_DISPLAY_NAME = makeUser({ displayName: null });

function successPayload(roleIds: string[] = [ADMIN_ROLE.id]) {
  const roles = roleIds.map((id) => ({
    __typename: "Role" as const,
    id,
    name: id === ADMIN_ROLE.id ? ADMIN_ROLE.name : MOD_ROLE.name,
  }));
  return {
    __typename: "AdminEditUserSuccess" as const,
    user: {
      __typename: "User" as const,
      id: "u-1",
      version: 42,
      displayName: "Alice 2",
      bio: "bio text",
      avatarUrl: null,
      roles,
    },
  };
}

function renderSheet({
  user = makeUser(),
  allRoles = [ADMIN_ROLE, MOD_ROLE],
  mocks = [],
  onDismiss = vi.fn(),
  onSaved = vi.fn(),
  onReloadRequested = vi.fn(),
  onDelete,
}: {
  user?: AdminUserProfileView | null;
  allRoles?: AdminRoleView[];
  mocks?: React.ComponentProps<typeof MockedProvider>["mocks"];
  onDismiss?: () => void;
  onSaved?: () => void;
  onReloadRequested?: () => void;
  onDelete?: (id: string) => Promise<void>;
} = {}) {
  renderWithIntl(
    <MockedProvider mocks={mocks}>
      <AdminUserProfileSheet
        open
        user={user}
        allRoles={allRoles}
        loading={false}
        queryError={null}
        onDismiss={onDismiss}
        onSaved={onSaved}
        onReloadRequested={onReloadRequested}
        onDelete={onDelete}
      />
    </MockedProvider>,
  );
  return { onDismiss, onSaved, onReloadRequested };
}

describe("AdminUserProfileSheet", () => {
  let warnSpy: ReturnType<typeof vi.spyOn> | null = null;
  let errorSpy: ReturnType<typeof vi.spyOn> | null = null;

  afterEach(() => {
    warnSpy?.mockRestore();
    warnSpy = null;
    errorSpy?.mockRestore();
    errorSpy = null;
  });

  it("renders profile fields and staged role checkboxes", async () => {
    const user = userEvent.setup();
    renderSheet();

    expect(screen.getByRole("heading", { name: /edit user/i })).toBeInTheDocument();
    expect(screen.getByLabelText(/display name/i)).toHaveValue("Alice");
    expect(screen.getByLabelText(/bio/i)).toHaveValue("bio text");
    expect(screen.getByRole("checkbox", { name: /admin/i })).toBeChecked();
    expect(screen.getByRole("checkbox", { name: /moderator/i })).not.toBeChecked();

    await user.click(screen.getByRole("checkbox", { name: /moderator/i }));

    expect(screen.getByRole("checkbox", { name: /moderator/i })).toBeChecked();
  });

  it("validates required display name before submitting", async () => {
    const user = userEvent.setup();
    renderSheet();

    await user.clear(screen.getByLabelText(/display name/i));
    await user.click(screen.getByRole("button", { name: /save changes/i }));

    expect(await screen.findByText(enMessages.Validation.required)).toBeInTheDocument();
  });

  it("saves a roles-only change for a user without a display name", async () => {
    const user = userEvent.setup();
    const onSaved = vi.fn();
    const variables = vi.fn<(variables: Record<string, unknown>) => boolean>(() => true);
    const mocks = [
      {
        request: { query: AdminEditUserDocument, variables },
        result: { data: { adminEditUser: successPayload([ADMIN_ROLE.id, MOD_ROLE.id]) } },
      },
    ];

    renderSheet({ user: USER_WITHOUT_DISPLAY_NAME, mocks, onSaved });

    await user.click(screen.getByRole("checkbox", { name: /moderator/i }));
    await user.click(screen.getByRole("button", { name: /save changes/i }));

    await waitFor(() => {
      expect(onSaved).toHaveBeenCalledTimes(1);
    });
    expect(screen.queryByText(enMessages.Validation.required)).not.toBeInTheDocument();
    expect(variables).toHaveBeenCalledTimes(1);
    expect(variables.mock.calls[0]?.[0]).toStrictEqual({
      id: "u-1",
      expectedVersion: 41,
      roleIds: [ADMIN_ROLE.id, MOD_ROLE.id],
    });
  });

  it("saves a bio-only change for a user without a display name and sends a null display name", async () => {
    const user = userEvent.setup();
    const onSaved = vi.fn();
    const mocks = [
      {
        request: {
          query: AdminEditUserDocument,
          variables: {
            id: "u-1",
            expectedVersion: 41,
            displayName: null,
            bio: "Updated bio",
            roleIds: [ADMIN_ROLE.id],
          },
        },
        result: { data: { adminEditUser: successPayload() } },
      },
    ];

    renderSheet({ user: USER_WITHOUT_DISPLAY_NAME, mocks, onSaved });

    await user.clear(screen.getByLabelText(/bio/i));
    await user.type(screen.getByLabelText(/bio/i), "Updated bio");
    await user.click(screen.getByRole("button", { name: /save changes/i }));

    await waitFor(() => {
      expect(onSaved).toHaveBeenCalledTimes(1);
    });
  });

  it("treats a whitespace-only display name as empty for a user without one", async () => {
    const user = userEvent.setup();
    const onSaved = vi.fn();
    const mocks = [
      {
        request: {
          query: AdminEditUserDocument,
          variables: {
            id: "u-1",
            expectedVersion: 41,
            displayName: null,
            bio: "Updated bio",
            roleIds: [ADMIN_ROLE.id],
          },
        },
        result: { data: { adminEditUser: successPayload() } },
      },
    ];

    renderSheet({ user: USER_WITHOUT_DISPLAY_NAME, mocks, onSaved });

    await user.type(screen.getByLabelText(/display name/i), " \u0085 ");
    await user.clear(screen.getByLabelText(/bio/i));
    await user.type(screen.getByLabelText(/bio/i), "Updated bio");
    await user.click(screen.getByRole("button", { name: /save changes/i }));

    await waitFor(() => {
      expect(onSaved).toHaveBeenCalledTimes(1);
    });
  });

  it("still validates a non-empty display name for a user without one", async () => {
    const user = userEvent.setup();
    const variables = vi.fn(() => true);
    const mocks = [
      {
        request: { query: AdminEditUserDocument, variables },
        result: { data: { adminEditUser: successPayload() } },
      },
    ];

    renderSheet({ user: USER_WITHOUT_DISPLAY_NAME, mocks });

    await user.type(screen.getByLabelText(/display name/i), "admin");
    await user.click(screen.getByRole("button", { name: /save changes/i }));

    expect(await screen.findByText(enMessages.Validation.reserved)).toBeInTheDocument();
    expect(variables).not.toHaveBeenCalled();
  });

  it("rejects a reserved display name via the shared schema", async () => {
    const user = userEvent.setup();
    renderSheet();

    await user.clear(screen.getByLabelText(/display name/i));
    await user.type(screen.getByLabelText(/display name/i), "admin");
    await user.click(screen.getByRole("button", { name: /save changes/i }));

    expect(await screen.findByText(enMessages.Validation.reserved)).toBeInTheDocument();
  });

  it("profile-only dirty save sends one adminEditUser mutation with final roles", async () => {
    const user = userEvent.setup();
    const onSaved = vi.fn();
    const mocks = [
      {
        request: {
          query: AdminEditUserDocument,
          variables: {
            id: "u-1",
            expectedVersion: 41,
            displayName: "Alice 2",
            bio: "bio text",
            roleIds: [ADMIN_ROLE.id],
          },
        },
        result: { data: { adminEditUser: successPayload() } },
      },
    ];

    renderSheet({ mocks, onSaved });

    await user.clear(screen.getByLabelText(/display name/i));
    await user.type(screen.getByLabelText(/display name/i), "Alice 2");
    await user.click(screen.getByRole("button", { name: /save changes/i }));

    await waitFor(() => {
      expect(onSaved).toHaveBeenCalledTimes(1);
    });
  });

  it("sends an empty bio string to clear a stored bio, not null", async () => {
    const user = userEvent.setup();
    const onSaved = vi.fn();
    // The API treats null as unchanged, so clearing a bio requires an empty string.
    const mocks = [
      {
        request: {
          query: AdminEditUserDocument,
          variables: {
            id: "u-1",
            expectedVersion: 41,
            displayName: "Alice",
            bio: "",
            roleIds: [ADMIN_ROLE.id],
          },
        },
        result: { data: { adminEditUser: successPayload() } },
      },
    ];

    renderSheet({ mocks, onSaved });

    await user.clear(screen.getByLabelText(/bio/i));
    await user.click(screen.getByRole("button", { name: /save changes/i }));

    await waitFor(() => {
      expect(onSaved).toHaveBeenCalledTimes(1);
    });
  });

  it("sends a null bio when an unset bio stays empty", async () => {
    const user = userEvent.setup();
    const onSaved = vi.fn();
    const mocks = [
      {
        request: {
          query: AdminEditUserDocument,
          variables: {
            id: "u-1",
            expectedVersion: 41,
            displayName: "Alice 2",
            bio: null,
            roleIds: [ADMIN_ROLE.id],
          },
        },
        result: { data: { adminEditUser: successPayload() } },
      },
    ];

    renderSheet({ user: makeUser({ bio: null }), mocks, onSaved });

    await user.clear(screen.getByLabelText(/display name/i));
    await user.type(screen.getByLabelText(/display name/i), "Alice 2");
    await user.click(screen.getByRole("button", { name: /save changes/i }));

    await waitFor(() => {
      expect(onSaved).toHaveBeenCalledTimes(1);
    });
  });

  it("preserves leading U+FEFF in a display name like Go strings.TrimSpace, not native trim", async () => {
    const user = userEvent.setup();
    const onSaved = vi.fn();
    const mocks = [
      {
        request: {
          query: AdminEditUserDocument,
          variables: {
            id: "u-1",
            expectedVersion: 41,
            displayName: "\uFEFFa",
            bio: "bio text",
            roleIds: [ADMIN_ROLE.id],
          },
        },
        result: { data: { adminEditUser: successPayload() } },
      },
    ];

    renderSheet({ mocks, onSaved });

    await user.clear(screen.getByLabelText(/display name/i));
    await user.type(screen.getByLabelText(/display name/i), "\uFEFFa");
    await user.click(screen.getByRole("button", { name: /save changes/i }));

    await waitFor(() => {
      expect(onSaved).toHaveBeenCalledTimes(1);
    });
  });

  it("ConcurrentUpdateError renders stale-edit copy and requests reload", async () => {
    const user = userEvent.setup();
    const onReloadRequested = vi.fn();
    const mocks = [
      {
        request: {
          query: AdminEditUserDocument,
          variables: {
            id: "u-1",
            expectedVersion: 41,
            displayName: "Alice 2",
            bio: "bio text",
            roleIds: [ADMIN_ROLE.id],
          },
        },
        result: {
          data: {
            adminEditUser: {
              __typename: "ConcurrentUpdateError" as const,
              message: "user has changed",
            },
          },
        },
      },
    ];

    renderSheet({ mocks, onReloadRequested });

    await user.clear(screen.getByLabelText(/display name/i));
    await user.type(screen.getByLabelText(/display name/i), "Alice 2");
    await user.click(screen.getByRole("button", { name: /save changes/i }));

    await waitFor(() => {
      expect(screen.getByRole("alert")).toHaveTextContent(
        "This user was changed by someone else. Reload and try again.",
      );
    });
    expect(onReloadRequested).toHaveBeenCalledTimes(1);
  });

  it("keeps the conflict banner when the reloaded user prop replaces the form", async () => {
    const user = userEvent.setup();
    const onReloadRequested = vi.fn();
    const mocks = [
      {
        request: {
          query: AdminEditUserDocument,
          variables: {
            id: "u-1",
            expectedVersion: 41,
            displayName: "Alice 2",
            bio: "bio text",
            roleIds: [ADMIN_ROLE.id],
          },
        },
        result: {
          data: {
            adminEditUser: {
              __typename: "ConcurrentUpdateError" as const,
              message: "user has changed",
            },
          },
        },
      },
    ];

    const renderTree = (u: AdminUserProfileView) => (
      <MockedProvider mocks={mocks}>
        <AdminUserProfileSheet
          open
          user={u}
          allRoles={[ADMIN_ROLE, MOD_ROLE]}
          loading={false}
          queryError={null}
          onDismiss={vi.fn()}
          onSaved={vi.fn()}
          onReloadRequested={onReloadRequested}
        />
      </MockedProvider>
    );

    const { rerender } = renderWithIntl(renderTree(makeUser()));

    await user.clear(screen.getByLabelText(/display name/i));
    await user.type(screen.getByLabelText(/display name/i), "Alice 2");
    await user.click(screen.getByRole("button", { name: /save changes/i }));

    await waitFor(() => {
      expect(screen.getByRole("alert")).toHaveTextContent(
        "This user was changed by someone else. Reload and try again.",
      );
    });
    expect(onReloadRequested).toHaveBeenCalledTimes(1);

    // The banner explains why the server values replaced the admin’s staged edits.
    rerender(renderTree(makeUser({ version: 99, displayName: "Server Name" })));

    await waitFor(() => {
      expect(screen.getByLabelText(/display name/i)).toHaveValue("Server Name");
    });
    expect(screen.getByRole("alert")).toHaveTextContent(
      "This user was changed by someone else. Reload and try again.",
    );

    // List and detail refetches can each replace the same cached user.
    rerender(renderTree(makeUser({ version: 100, displayName: "Server Name 2" })));

    await waitFor(() => {
      expect(screen.getByLabelText(/display name/i)).toHaveValue("Server Name 2");
    });
    expect(screen.getByRole("alert")).toHaveTextContent(
      "This user was changed by someone else. Reload and try again.",
    );
  });

  it("roles-only dirty save omits profile fields and sends final roleIds", async () => {
    const user = userEvent.setup();
    const onSaved = vi.fn();
    const mocks = [
      {
        request: {
          query: AdminEditUserDocument,
          variables: {
            id: "u-1",
            expectedVersion: 41,
            roleIds: [ADMIN_ROLE.id, MOD_ROLE.id],
          },
        },
        result: { data: { adminEditUser: successPayload([ADMIN_ROLE.id, MOD_ROLE.id]) } },
      },
    ];

    renderSheet({ mocks, onSaved });

    await user.click(screen.getByRole("checkbox", { name: /moderator/i }));
    await user.click(screen.getByRole("button", { name: /save changes/i }));

    await waitFor(() => {
      expect(onSaved).toHaveBeenCalledTimes(1);
    });
  });

  it("profile and roles dirty save sends a single combined mutation", async () => {
    const user = userEvent.setup();
    const onSaved = vi.fn();
    const mocks = [
      {
        request: {
          query: AdminEditUserDocument,
          variables: {
            id: "u-1",
            expectedVersion: 41,
            displayName: "Alice 2",
            bio: "bio text",
            roleIds: [ADMIN_ROLE.id, MOD_ROLE.id],
          },
        },
        result: { data: { adminEditUser: successPayload([ADMIN_ROLE.id, MOD_ROLE.id]) } },
      },
    ];

    renderSheet({ mocks, onSaved });

    await user.clear(screen.getByLabelText(/display name/i));
    await user.type(screen.getByLabelText(/display name/i), "Alice 2");
    await user.click(screen.getByRole("checkbox", { name: /moderator/i }));
    await user.click(screen.getByRole("button", { name: /save changes/i }));

    await waitFor(() => {
      expect(onSaved).toHaveBeenCalledTimes(1);
    });
  });

  it("InputValidationError renders the rejected copy, not the server message", async () => {
    const user = userEvent.setup();
    const mocks = [
      {
        request: {
          query: AdminEditUserDocument,
          variables: {
            id: "u-1",
            expectedVersion: 41,
            displayName: "Alice 2",
            bio: "bio text",
            roleIds: [ADMIN_ROLE.id],
          },
        },
        result: {
          data: {
            adminEditUser: {
              __typename: "InputValidationError" as const,
              field: "displayName",
              message: "display name is taken",
            },
          },
        },
      },
    ];

    renderSheet({ mocks });

    await user.clear(screen.getByLabelText(/display name/i));
    await user.type(screen.getByLabelText(/display name/i), "Alice 2");
    await user.click(screen.getByRole("button", { name: /save changes/i }));

    await waitFor(() => {
      expect(screen.getByRole("alert")).toHaveTextContent(enMessages.Validation.rejected);
      expect(screen.queryByText("display name is taken")).not.toBeInTheDocument();
    });
  });

  it("CannotRevokeOwnAdminRoleError renders the self-demotion banner", async () => {
    const user = userEvent.setup();
    const mocks = [
      {
        request: {
          query: AdminEditUserDocument,
          variables: {
            id: "u-1",
            expectedVersion: 41,
            roleIds: [],
          },
        },
        result: {
          data: {
            adminEditUser: {
              __typename: "CannotRevokeOwnAdminRoleError" as const,
              message: "Cannot revoke your own admin role",
            },
          },
        },
      },
    ];

    renderSheet({ mocks, allRoles: [ADMIN_ROLE] });

    await user.click(screen.getByRole("checkbox", { name: /admin/i }));
    await user.click(screen.getByRole("button", { name: /save changes/i }));

    await waitFor(() => {
      expect(screen.getByRole("alert")).toHaveTextContent(enMessages.Admin.cannotRevokeOwnAdmin);
      expect(screen.queryByText("Cannot revoke your own admin role")).not.toBeInTheDocument();
    });
  });

  it("FORBIDDEN transport rejection shows permission copy without logging err.message", async () => {
    const user = userEvent.setup();
    const mocks = [
      {
        request: {
          query: AdminEditUserDocument,
          variables: {
            id: "u-1",
            expectedVersion: 41,
            displayName: "Alice 2",
            bio: "bio text",
            roleIds: [ADMIN_ROLE.id],
          },
        },
        error: makeCodedError("FORBIDDEN"),
      },
    ];

    errorSpy = vi.spyOn(console, "error").mockImplementation(() => {});
    warnSpy = vi.spyOn(console, "warn").mockImplementation(() => {});
    renderSheet({ mocks });

    await user.clear(screen.getByLabelText(/display name/i));
    await user.type(screen.getByLabelText(/display name/i), "Alice 2");
    await user.click(screen.getByRole("button", { name: /save changes/i }));

    await waitFor(() => {
      expect(screen.getByRole("alert")).toHaveTextContent(/do not have permission/i);
    });
    expect(warnSpy).toHaveBeenCalledWith(
      expect.stringContaining("adminEditUser rejected"),
      expect.objectContaining({ codes: ["FORBIDDEN"] }),
    );
    expect(warnSpy).not.toHaveBeenCalledWith(
      expect.anything(),
      expect.objectContaining({ message: expect.anything() }),
    );
  });

  it("UNAUTHENTICATED transport rejection shows session-expired copy", async () => {
    const user = userEvent.setup();
    const mocks = [
      {
        request: {
          query: AdminEditUserDocument,
          variables: {
            id: "u-1",
            expectedVersion: 41,
            displayName: "Alice 2",
            bio: "bio text",
            roleIds: [ADMIN_ROLE.id],
          },
        },
        error: makeCodedError("UNAUTHENTICATED"),
      },
    ];

    errorSpy = vi.spyOn(console, "error").mockImplementation(() => {});
    warnSpy = vi.spyOn(console, "warn").mockImplementation(() => {});
    renderSheet({ mocks });

    await user.clear(screen.getByLabelText(/display name/i));
    await user.type(screen.getByLabelText(/display name/i), "Alice 2");
    await user.click(screen.getByRole("button", { name: /save changes/i }));

    await waitFor(() => {
      expect(screen.getByRole("alert")).toHaveTextContent(/session has expired/i);
    });
    expect(warnSpy).toHaveBeenCalledWith(
      expect.stringContaining("adminEditUser rejected"),
      expect.objectContaining({ codes: ["UNAUTHENTICATED"] }),
    );
    // The redact-err-message rule forbids logging err.message.
    expect(warnSpy).not.toHaveBeenCalledWith(
      expect.anything(),
      expect.objectContaining({ message: expect.anything() }),
    );
  });

  it("unrecognized error code falls back to generic unexpected-error copy", async () => {
    const user = userEvent.setup();
    const mocks = [
      {
        request: {
          query: AdminEditUserDocument,
          variables: {
            id: "u-1",
            expectedVersion: 41,
            displayName: "Alice 2",
            bio: "bio text",
            roleIds: [ADMIN_ROLE.id],
          },
        },
        error: makeCodedError("SOME_NEW_CODE"),
      },
    ];

    errorSpy = vi.spyOn(console, "error").mockImplementation(() => {});
    warnSpy = vi.spyOn(console, "warn").mockImplementation(() => {});
    renderSheet({ mocks });

    await user.clear(screen.getByLabelText(/display name/i));
    await user.type(screen.getByLabelText(/display name/i), "Alice 2");
    await user.click(screen.getByRole("button", { name: /save changes/i }));

    await waitFor(() => {
      expect(screen.getByRole("alert")).toHaveTextContent(/unexpected error/i);
    });
    expect(warnSpy).toHaveBeenCalledWith(
      expect.stringContaining("adminEditUser rejected"),
      expect.objectContaining({ codes: ["SOME_NEW_CODE"] }),
    );
    expect(warnSpy).not.toHaveBeenCalledWith(
      expect.anything(),
      expect.objectContaining({ message: expect.anything() }),
    );
  });

  it("shows the loading indicator while the lazy query is in flight", () => {
    renderWithIntl(
      <MockedProvider mocks={[]}>
        <AdminUserProfileSheet
          open
          user={null}
          allRoles={[]}
          loading
          queryError={null}
          onDismiss={vi.fn()}
          onSaved={vi.fn()}
        />
      </MockedProvider>,
    );

    expect(screen.getByTestId("admin-user-sheet-loading")).toHaveTextContent(/loading user/i);
    expect(screen.queryByLabelText(/display name/i)).not.toBeInTheDocument();
  });

  it("does not flash 'User not found.' while the sheet is closing", () => {
    renderWithIntl(
      <MockedProvider mocks={[]}>
        <AdminUserProfileSheet
          open={false}
          user={null}
          allRoles={[]}
          loading={false}
          queryError={null}
          onDismiss={vi.fn()}
          onSaved={vi.fn()}
        />
      </MockedProvider>,
    );

    expect(screen.queryByText(/user not found/i)).not.toBeInTheDocument();
  });

  it("omits the danger-zone delete button when onDelete is not provided", () => {
    renderSheet();
    expect(screen.queryByTestId("admin-delete-user-trigger")).not.toBeInTheDocument();
  });

  it("renders the danger-zone delete button when onDelete is provided", () => {
    renderSheet({ onDelete: vi.fn() });
    expect(screen.getByTestId("admin-delete-user-trigger")).toBeInTheDocument();
  });

  it("confirms deletion and calls onDelete with the user id", async () => {
    const user = userEvent.setup();
    const onDelete = vi.fn<(id: string) => Promise<void>>().mockResolvedValue(undefined);
    renderSheet({ onDelete });

    await user.click(screen.getByTestId("admin-delete-user-trigger"));
    await user.click(screen.getByTestId("admin-delete-user-confirm"));

    await waitFor(() => {
      expect(onDelete).toHaveBeenCalledWith("u-1");
    });
  });

  it("shows the forbidden copy and keeps the dialog open when onDelete rejects with FORBIDDEN", async () => {
    const user = userEvent.setup();
    warnSpy = vi.spyOn(console, "warn").mockImplementation(() => {});
    const onDelete = vi
      .fn<(id: string) => Promise<void>>()
      .mockRejectedValue(makeCodedError("FORBIDDEN"));
    renderSheet({ onDelete });

    await user.click(screen.getByTestId("admin-delete-user-trigger"));
    await user.click(screen.getByTestId("admin-delete-user-confirm"));

    await waitFor(() => {
      expect(screen.getByTestId("admin-delete-user-error")).toHaveTextContent(/cannot be deleted/i);
    });
    expect(screen.getByTestId("admin-delete-user-confirm")).toBeInTheDocument();
    expect(warnSpy).toHaveBeenCalledWith(
      expect.stringContaining("adminDeleteUser rejected"),
      expect.objectContaining({ codes: ["FORBIDDEN"] }),
    );
  });
});
