// @vitest-environment happy-dom
import { act, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { renderWithIntl } from "@/test/render-with-intl";

const mockUsePathname = vi.fn();
const mockPush = vi.fn();
const mockSearchParams = new URLSearchParams("");
vi.mock("next/navigation", () => ({
  useRouter: () => ({ push: mockPush, replace: vi.fn() }),
  usePathname: () => mockUsePathname(),
  useSearchParams: () => mockSearchParams,
}));

vi.mock("./logout-button", () => ({
  LogoutButton: () => (
    <button type="button" data-testid="logout-button">
      Sign out
    </button>
  ),
}));

import { LogoDrawer } from "./logo-drawer";

const SIGNED_IN_USER = { email: "user@example.com" };

beforeEach(() => {
  mockUsePathname.mockReturnValue("/cardgroups");
  mockPush.mockClear();
});

afterEach(() => {
  vi.restoreAllMocks();
});

describe("<LogoDrawer>", () => {
  it("logo trigger opens the drawer and shows the Cardgroups link", async () => {
    const user = userEvent.setup();
    renderWithIntl(<LogoDrawer user={SIGNED_IN_USER} isAdmin={false} />);

    await user.click(screen.getByRole("button", { name: "Open menu" }));

    expect(screen.getByRole("link", { name: /cardgroups/i })).toBeInTheDocument();
  });

  it("drawer shows the Catalog link pointing at /catalog", async () => {
    const user = userEvent.setup();
    renderWithIntl(<LogoDrawer user={SIGNED_IN_USER} isAdmin={false} />);

    await user.click(screen.getByRole("button", { name: "Open menu" }));

    const catalogLink = screen.getByRole("link", { name: /catalog/i });
    expect(catalogLink).toBeInTheDocument();
    expect(catalogLink).toHaveAttribute("href", "/catalog");
  });

  it("drawer shows the Progress link pointing at /stats", async () => {
    const user = userEvent.setup();
    renderWithIntl(<LogoDrawer user={SIGNED_IN_USER} isAdmin={false} />);

    await user.click(screen.getByRole("button", { name: "Open menu" }));

    const progressLink = screen.getByRole("link", { name: /progress/i });
    expect(progressLink).toBeInTheDocument();
    expect(progressLink).toHaveAttribute("href", "/stats");
  });

  it("logo is a home link with aria-label='Flamingo home' and href='/'", () => {
    renderWithIntl(<LogoDrawer user={SIGNED_IN_USER} isAdmin={false} />);

    const logoLink = screen.getByRole("link", { name: /flamingo home/i });
    expect(logoLink).toBeInTheDocument();
    expect(logoLink).toHaveAttribute("href", "/");
  });

  it("isAdmin=false does not render any admin nav links", async () => {
    const user = userEvent.setup();
    renderWithIntl(<LogoDrawer user={SIGNED_IN_USER} isAdmin={false} />);

    await user.click(screen.getByRole("button", { name: "Open menu" }));

    expect(screen.queryByRole("link", { name: /^users$/i })).not.toBeInTheDocument();
    expect(screen.queryByRole("link", { name: /^roles$/i })).not.toBeInTheDocument();
  });

  it("isAdmin=true renders the admin nav links with correct hrefs", async () => {
    const user = userEvent.setup();
    renderWithIntl(<LogoDrawer user={SIGNED_IN_USER} isAdmin={true} />);

    await user.click(screen.getByRole("button", { name: "Open menu" }));

    const usersLink = screen.getByRole("link", { name: /^users$/i });
    expect(usersLink).toBeInTheDocument();
    expect(usersLink).toHaveAttribute("href", "/admin/users");

    const rolesLink = screen.getByRole("link", { name: /^roles$/i });
    expect(rolesLink).toBeInTheDocument();
    expect(rolesLink).toHaveAttribute("href", "/admin/roles");
  });

  it("Profile link in the bottom block has href=/profile and is present for signed-in users", async () => {
    const user = userEvent.setup();
    renderWithIntl(<LogoDrawer user={SIGNED_IN_USER} isAdmin={false} />);

    await user.click(screen.getByRole("button", { name: "Open menu" }));

    const bottomBlock = screen.getByTestId("bottom-block");
    const profileLink = within(bottomBlock).getByRole("link", { name: /profile/i });
    expect(profileLink).toBeInTheDocument();
    expect(profileLink).toHaveAttribute("href", "/profile");
  });

  it("anonymous user (user === null): drawer body shows a Sign in link but no nav items and no email", async () => {
    const user = userEvent.setup();
    renderWithIntl(<LogoDrawer user={null} isAdmin={false} />);

    await user.click(screen.getByRole("button", { name: "Open menu" }));

    expect(screen.getByRole("link", { name: /sign in/i })).toBeInTheDocument();
    expect(screen.queryByRole("link", { name: /cardgroups/i })).not.toBeInTheDocument();
    expect(screen.queryByRole("link", { name: /profile/i })).not.toBeInTheDocument();
    expect(screen.queryByText(/@/)).not.toBeInTheDocument();
  });

  it("anonymous user (user === null): no LogoutButton in the drawer body", async () => {
    const user = userEvent.setup();
    renderWithIntl(<LogoDrawer user={null} isAdmin={false} />);

    await user.click(screen.getByRole("button", { name: "Open menu" }));

    expect(screen.queryByTestId("logout-button")).not.toBeInTheDocument();
  });

  it("signed-in user: email address is not shown in the drawer body", async () => {
    const user = userEvent.setup();
    renderWithIntl(<LogoDrawer user={SIGNED_IN_USER} isAdmin={false} />);

    await user.click(screen.getByRole("button", { name: "Open menu" }));

    expect(screen.queryByText("user@example.com")).not.toBeInTheDocument();
  });

  it("signed-in user: LogoutButton is visible in the drawer body", async () => {
    const user = userEvent.setup();
    renderWithIntl(<LogoDrawer user={SIGNED_IN_USER} isAdmin={false} />);

    await user.click(screen.getByRole("button", { name: "Open menu" }));

    expect(screen.getByTestId("logout-button")).toBeInTheDocument();
  });

  it("signed-in user with null email: drawer shows nav items but no email text", async () => {
    const user = userEvent.setup();
    renderWithIntl(<LogoDrawer user={{ email: null }} isAdmin={false} />);

    await user.click(screen.getByRole("button", { name: "Open menu" }));

    expect(screen.getByRole("link", { name: /cardgroups/i })).toBeInTheDocument();
    expect(screen.queryByText(/@/)).not.toBeInTheDocument();
    expect(screen.getByTestId("logout-button")).toBeInTheDocument();
  });

  it("S-C1: on /cardgroups the '+' (Add new cardgroup) dispatches a cancelable add-cardgroup event and falls back to /cardgroups/new when unhandled", async () => {
    const user = userEvent.setup();
    mockUsePathname.mockReturnValue("/cardgroups");
    const listener = vi.fn();
    window.addEventListener("flamingo:add-cardgroup", listener);
    renderWithIntl(<LogoDrawer user={SIGNED_IN_USER} isAdmin={false} />);

    await user.click(screen.getByRole("button", { name: /add new cardgroup/i }));

    expect(listener).toHaveBeenCalledTimes(1);
    const event = listener.mock.calls[0]?.[0] as CustomEvent;
    expect(event.cancelable).toBe(true);
    expect(event.detail).toBeNull();
    expect(mockPush).toHaveBeenCalledWith("/cardgroups/new");

    window.removeEventListener("flamingo:add-cardgroup", listener);
  });

  it("S-C1b: on /cardgroups the '+' does not navigate when the add-cardgroup event is handled", async () => {
    const user = userEvent.setup();
    mockUsePathname.mockReturnValue("/cardgroups");
    const listener = vi.fn((event: Event) => event.preventDefault());
    window.addEventListener("flamingo:add-cardgroup", listener);
    renderWithIntl(<LogoDrawer user={SIGNED_IN_USER} isAdmin={false} />);

    await user.click(screen.getByRole("button", { name: /add new cardgroup/i }));

    expect(listener).toHaveBeenCalledTimes(1);
    expect(mockPush).not.toHaveBeenCalled();

    window.removeEventListener("flamingo:add-cardgroup", listener);
  });

  it("malformed edit path: '+' button is not rendered when the segment is a malformed percent-escape", () => {
    mockUsePathname.mockReturnValue("/cardgroups/abc%ZZ/edit");
    renderWithIntl(<LogoDrawer user={SIGNED_IN_USER} isAdmin={false} />);
    expect(screen.queryByRole("button", { name: /add new/i })).toBeNull();
  });

  it("S-L1: on /learn/:id the '+' (Add new card) dispatches a cancelable add-card event and falls back to /cards/new with a return param when unhandled", async () => {
    const user = userEvent.setup();
    mockUsePathname.mockReturnValue("/learn/abc-123");
    const listener = vi.fn();
    window.addEventListener("flamingo:add-card", listener);
    renderWithIntl(<LogoDrawer user={SIGNED_IN_USER} isAdmin={false} />);

    await user.click(screen.getByRole("button", { name: /add new card/i }));

    expect(listener).toHaveBeenCalledTimes(1);
    const event = listener.mock.calls[0]?.[0] as CustomEvent<{ cardgroupId: string }>;
    expect(event.cancelable).toBe(true);
    expect(event.detail).toEqual({ cardgroupId: "abc-123" });
    expect(mockPush).toHaveBeenCalledWith(
      "/cards/new?cardgroup=abc-123&returnTo=%2Flearn%2Fabc-123",
    );

    window.removeEventListener("flamingo:add-card", listener);
  });

  it("S-L1b: on /learn/:id the '+' does not navigate when the add-card event is handled", async () => {
    const user = userEvent.setup();
    mockUsePathname.mockReturnValue("/learn/abc-123");
    const listener = vi.fn((event: Event) => event.preventDefault());
    window.addEventListener("flamingo:add-card", listener);
    renderWithIntl(<LogoDrawer user={SIGNED_IN_USER} isAdmin={false} />);

    await user.click(screen.getByRole("button", { name: /add new card/i }));

    expect(listener).toHaveBeenCalledTimes(1);
    expect(mockPush).not.toHaveBeenCalled();

    window.removeEventListener("flamingo:add-card", listener);
  });

  it("S-R1: on /admin/roles the '+' (Add new role) opens the create sheet by writing ?new=true to the URL", async () => {
    const user = userEvent.setup();
    mockUsePathname.mockReturnValue("/admin/roles");
    renderWithIntl(<LogoDrawer user={SIGNED_IN_USER} isAdmin={true} />);

    await user.click(screen.getByRole("button", { name: /add new role/i }));

    expect(mockPush).toHaveBeenCalledTimes(1);
    const target = mockPush.mock.calls[0]?.[0] as string;
    expect(target).toContain("new=true");
  });

  it("S-M1: on /admin/masters the '+' (Add new master) opens the create sheet by writing ?new=true to the URL", async () => {
    const user = userEvent.setup();
    mockUsePathname.mockReturnValue("/admin/masters");
    renderWithIntl(<LogoDrawer user={SIGNED_IN_USER} isAdmin={true} />);

    await user.click(screen.getByRole("button", { name: /add new master/i }));

    expect(mockPush).toHaveBeenCalledTimes(1);
    const target = mockPush.mock.calls[0]?.[0] as string;
    expect(target).toContain("new=true");
  });

  it("S-G1: on an unknown route (/profile) the '+' button is not rendered", () => {
    mockUsePathname.mockReturnValue("/profile");
    renderWithIntl(<LogoDrawer user={SIGNED_IN_USER} isAdmin={false} />);
    expect(screen.queryByRole("button", { name: /add new/i })).toBeNull();
  });

  it("S-G2: anonymous user (user === null) sees no '+' button on any create route", () => {
    mockUsePathname.mockReturnValue("/cardgroups");
    renderWithIntl(<LogoDrawer user={null} isAdmin={false} />);
    expect(screen.queryByRole("button", { name: /add new/i })).toBeNull();
  });

  it("S-G3: the '+' button receives keyboard focus before the menu trigger (order: logo · + · menu)", async () => {
    const user = userEvent.setup();
    mockUsePathname.mockReturnValue("/cardgroups");
    renderWithIntl(<LogoDrawer user={SIGNED_IN_USER} isAdmin={false} />);

    const addButton = screen.getByRole("button", { name: /add new cardgroup/i });
    const menuButton = screen.getByRole("button", { name: "Open menu" });

    addButton.focus();
    expect(addButton).toHaveFocus();
    await user.tab();
    expect(menuButton).toHaveFocus();
  });

  it("shows the search trigger on /cardgroups and dispatches flamingo:open-search on click", async () => {
    mockUsePathname.mockReturnValue("/cardgroups");
    const user = userEvent.setup();
    const openSpy = vi.fn();
    window.addEventListener("flamingo:open-search", openSpy);
    renderWithIntl(<LogoDrawer user={SIGNED_IN_USER} isAdmin={false} />);

    await user.click(screen.getByRole("button", { name: "Search" }));

    expect(openSpy).toHaveBeenCalledTimes(1);
    window.removeEventListener("flamingo:open-search", openSpy);
  });

  it("shows the search trigger on the catalog deck-detail route /catalog/[id]", () => {
    mockUsePathname.mockReturnValue("/catalog/abc");
    renderWithIntl(<LogoDrawer user={SIGNED_IN_USER} isAdmin={false} />);

    expect(screen.getByRole("button", { name: "Search" })).toBeInTheDocument();
  });

  it("hides the search trigger on a non-filterable route", () => {
    mockUsePathname.mockReturnValue("/profile");
    renderWithIntl(<LogoDrawer user={SIGNED_IN_USER} isAdmin={false} />);

    expect(screen.queryByRole("button", { name: "Search" })).not.toBeInTheDocument();
  });

  it("shows the active dot when search-state active is true", () => {
    mockUsePathname.mockReturnValue("/cardgroups");
    renderWithIntl(<LogoDrawer user={SIGNED_IN_USER} isAdmin={false} />);
    expect(screen.queryByTestId("header-search-active-dot")).not.toBeInTheDocument();

    act(() => {
      window.dispatchEvent(
        new CustomEvent("flamingo:search-state", {
          detail: { active: true, visible: false },
        }),
      );
    });

    expect(screen.getByTestId("header-search-active-dot")).toBeInTheDocument();
  });

  it("returns focus to the trigger when the bar closes (visible true -> false)", () => {
    mockUsePathname.mockReturnValue("/cardgroups");
    renderWithIntl(<LogoDrawer user={SIGNED_IN_USER} isAdmin={false} />);
    const trigger = screen.getByRole("button", { name: "Search" });

    act(() => {
      window.dispatchEvent(
        new CustomEvent("flamingo:search-state", {
          detail: { active: false, visible: true },
        }),
      );
    });
    expect(trigger).toHaveAttribute("aria-expanded", "true");

    act(() => {
      window.dispatchEvent(
        new CustomEvent("flamingo:search-state", {
          detail: { active: false, visible: false },
        }),
      );
    });
    expect(trigger).toHaveAttribute("aria-expanded", "false");

    expect(trigger).toHaveFocus();
  });

  describe("deck-add-menu '+' on deck-detail routes", () => {
    it("master edit: '+' opens a menu with Add card + Batch import (no Merge)", async () => {
      const user = userEvent.setup();
      mockUsePathname.mockReturnValue("/admin/masters/m-1/edit");
      renderWithIntl(<LogoDrawer user={SIGNED_IN_USER} isAdmin />);

      await user.click(screen.getByRole("button", { name: "Add" }));
      expect(screen.getByRole("menuitem", { name: /add card/i })).toBeInTheDocument();
      expect(screen.getByRole("menuitem", { name: /batch import/i })).toBeInTheDocument();
      expect(screen.queryByRole("menuitem", { name: /merge/i })).not.toBeInTheDocument();
    });

    it("master edit: Batch import item dispatches flamingo:batch-import with ownerId", async () => {
      const user = userEvent.setup();
      mockUsePathname.mockReturnValue("/admin/masters/m-1/edit");
      const onEvent = vi.fn();
      window.addEventListener("flamingo:batch-import", onEvent as EventListener);
      renderWithIntl(<LogoDrawer user={SIGNED_IN_USER} isAdmin />);

      await user.click(screen.getByRole("button", { name: "Add" }));
      await user.click(screen.getByRole("menuitem", { name: /batch import/i }));
      window.removeEventListener("flamingo:batch-import", onEvent as EventListener);

      expect(onEvent).toHaveBeenCalledTimes(1);
      expect((onEvent.mock.calls[0]?.[0] as CustomEvent | undefined)?.detail).toEqual({
        ownerId: "m-1",
      });
    });

    it("cardgroup edit: menu has Merge, and Add card falls back to /cards/new when uncancelled", async () => {
      const user = userEvent.setup();
      mockUsePathname.mockReturnValue("/cardgroups/abc/edit");
      renderWithIntl(<LogoDrawer user={SIGNED_IN_USER} isAdmin={false} />);

      await user.click(screen.getByRole("button", { name: "Add" }));
      expect(screen.getByRole("menuitem", { name: /merge from catalog/i })).toBeInTheDocument();
      await user.click(screen.getByRole("menuitem", { name: /add card/i }));
      expect(mockPush).toHaveBeenCalledWith("/cards/new?cardgroup=abc");
    });

    it("cardgroup edit: Add card does not navigate when the event is cancelled", async () => {
      const user = userEvent.setup();
      mockUsePathname.mockReturnValue("/cardgroups/abc/edit");
      const listener = vi.fn((event: Event) => event.preventDefault());
      window.addEventListener("flamingo:add-card", listener);
      renderWithIntl(<LogoDrawer user={SIGNED_IN_USER} isAdmin={false} />);

      await user.click(screen.getByRole("button", { name: "Add" }));
      await user.click(screen.getByRole("menuitem", { name: /add card/i }));

      expect(listener).toHaveBeenCalledTimes(1);
      expect(mockPush).not.toHaveBeenCalled();
      window.removeEventListener("flamingo:add-card", listener);
    });

    it("master edit: Add card dispatches flamingo:add-master-card with masterId", async () => {
      const user = userEvent.setup();
      mockUsePathname.mockReturnValue("/admin/masters/m-1/edit");
      const onEvent = vi.fn();
      window.addEventListener("flamingo:add-master-card", onEvent as EventListener);
      renderWithIntl(<LogoDrawer user={SIGNED_IN_USER} isAdmin />);

      await user.click(screen.getByRole("button", { name: "Add" }));
      await user.click(screen.getByRole("menuitem", { name: /add card/i }));
      window.removeEventListener("flamingo:add-master-card", onEvent as EventListener);

      expect(onEvent).toHaveBeenCalledTimes(1);
      expect((onEvent.mock.calls[0]?.[0] as CustomEvent | undefined)?.detail).toEqual({
        masterId: "m-1",
      });
    });

    it("cardgroup edit: Merge item dispatches flamingo:merge with ownerId", async () => {
      const user = userEvent.setup();
      mockUsePathname.mockReturnValue("/cardgroups/abc/edit");
      const onEvent = vi.fn();
      window.addEventListener("flamingo:merge", onEvent as EventListener);
      renderWithIntl(<LogoDrawer user={SIGNED_IN_USER} isAdmin={false} />);

      await user.click(screen.getByRole("button", { name: "Add" }));
      await user.click(screen.getByRole("menuitem", { name: /merge from catalog/i }));
      window.removeEventListener("flamingo:merge", onEvent as EventListener);

      expect(onEvent).toHaveBeenCalledTimes(1);
      expect((onEvent.mock.calls[0]?.[0] as CustomEvent | undefined)?.detail).toEqual({
        ownerId: "abc",
      });
    });
  });
});
