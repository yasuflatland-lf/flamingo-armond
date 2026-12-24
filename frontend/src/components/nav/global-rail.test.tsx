// @vitest-environment happy-dom
import { act, fireEvent, screen, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { renderWithIntl } from "@/test/render-with-intl";

vi.mock("next/link", () => ({
  default: ({
    children,
    ...rest
  }: React.AnchorHTMLAttributes<HTMLAnchorElement> & { children?: React.ReactNode }) => (
    <a {...rest}>{children}</a>
  ),
}));

const mockUsePathname = vi.fn();
vi.mock("next/navigation", () => ({
  useRouter: vi.fn(() => ({ replace: vi.fn(), refresh: vi.fn(), push: vi.fn() })),
  usePathname: () => mockUsePathname(),
}));

const mockLogout = vi.fn();
vi.mock("./use-logout", () => ({
  useLogout: () => mockLogout,
}));

import { SidebarProvider } from "@/components/ui/sidebar";
import { GlobalRail } from "./global-rail";

beforeEach(() => {
  Object.defineProperty(window, "matchMedia", {
    writable: true,
    configurable: true,
    value: vi.fn().mockImplementation((query: string) => ({
      matches: false,
      media: query,
      onchange: null,
      addEventListener: vi.fn(),
      removeEventListener: vi.fn(),
      addListener: vi.fn(),
      removeListener: vi.fn(),
      dispatchEvent: vi.fn(),
    })),
  });
  mockUsePathname.mockReturnValue("/");
  mockLogout.mockReset();
});

afterEach(() => {
  vi.restoreAllMocks();
});

function renderRail(
  props: React.ComponentProps<typeof GlobalRail>,
  options?: { defaultOpen?: boolean },
) {
  return renderWithIntl(
    <SidebarProvider defaultOpen={options?.defaultOpen}>
      <GlobalRail {...props} />
    </SidebarProvider>,
  );
}

function getFooter(container: HTMLElement): HTMLElement {
  const footer = container.querySelector<HTMLElement>("[data-sidebar='footer']");
  if (!footer) throw new Error("[data-sidebar='footer'] element not found");
  return footer;
}

describe("<GlobalRail>", () => {
  describe("S1 — items render when signed in", () => {
    it("renders Cardgroups and the two admin items (Users / Roles) with correct hrefs when isAdmin=true", () => {
      mockUsePathname.mockReturnValue("/");
      renderRail({ user: { email: "u@example.com" }, isAdmin: true });

      expect(screen.getByRole("link", { name: /cardgroups/i })).toHaveAttribute(
        "href",
        "/cardgroups",
      );
      expect(screen.getByRole("link", { name: /users/i })).toHaveAttribute("href", "/admin/users");
      expect(screen.getByRole("link", { name: /roles/i })).toHaveAttribute("href", "/admin/roles");
      expect(screen.queryByRole("link", { name: /settings/i })).toBeNull();
    });

    it("renders the Catalog link pointing at /catalog when signed in", () => {
      mockUsePathname.mockReturnValue("/");
      renderRail({ user: { email: "u@example.com" }, isAdmin: false });

      expect(screen.getByRole("link", { name: /catalog/i })).toHaveAttribute("href", "/catalog");
    });

    it("renders the Progress link pointing at /stats when signed in", () => {
      mockUsePathname.mockReturnValue("/");
      renderRail({ user: { email: "u@example.com" }, isAdmin: false });

      expect(screen.getByRole("link", { name: /progress/i })).toHaveAttribute("href", "/stats");
    });
  });

  describe("S2 — Admin gate", () => {
    it("does not render any of the admin links when isAdmin=false", () => {
      mockUsePathname.mockReturnValue("/");
      renderRail({ user: { email: "u@example.com" }, isAdmin: false });

      expect(screen.queryByRole("link", { name: /users/i })).toBeNull();
      expect(screen.queryByRole("link", { name: /roles/i })).toBeNull();

      expect(screen.getByRole("link", { name: /cardgroups/i })).toBeInTheDocument();
      expect(screen.getByRole("link", { name: /profile/i })).toBeInTheDocument();
    });
  });

  describe("S3 — active state from pathname", () => {
    it.each([
      ["/cardgroups/abc/cards", /cardgroups/i, true],
      ["/learn/abc", /cardgroups/i, true],
      ["/catalog", /catalog/i, true],
      ["/stats", /progress/i, true],
      ["/catalog/some-deck", /catalog/i, false],
      ["/admin/users", /users/i, true],
      ["/admin", /users/i, true],
      ["/admin/strange-unknown", /users/i, true],
      ["/admin/roles", /roles/i, true],
      ["/profile", /profile/i, true],
      ["/profile/change-email", /profile/i, true],
    ] as const)("%s marks exactly one link as the current page", (pathname, name, isAdmin) => {
      mockUsePathname.mockReturnValue(pathname);
      renderRail({ user: { email: "u@example.com" }, isAdmin });

      expect(screen.getAllByRole("link", { current: "page" })).toEqual([
        screen.getByRole("link", { name }),
      ]);
    });
  });

  describe("S4a — logo navigation link", () => {
    it("renders a Flamingo home link pointing to /", () => {
      mockUsePathname.mockReturnValue("/");
      renderRail({ user: { email: "u@example.com" }, isAdmin: false });

      const logoLink = screen.getByRole("link", { name: /flamingo home/i });
      expect(logoLink).toBeInTheDocument();
      expect(logoLink).toHaveAttribute("href", "/");
    });
  });

  describe("S5 — anonymous user", () => {
    it("renders a Sign in link in the footer and no authenticated nav items when user is null", () => {
      mockUsePathname.mockReturnValue("/cardgroups");
      renderRail({ user: null, isAdmin: false });

      expect(screen.getByRole("link", { name: /sign in/i })).toBeInTheDocument();

      expect(screen.queryByRole("link", { name: /cardgroups/i })).toBeNull();
      expect(screen.queryByRole("link", { name: /profile/i })).toBeNull();
      expect(screen.queryByRole("link", { name: /users/i })).toBeNull();
      expect(screen.queryByRole("link", { name: /roles/i })).toBeNull();

      expect(screen.queryByRole("button", { name: /logout/i })).toBeNull();

      expect(screen.getByRole("link", { name: /flamingo home/i })).toBeInTheDocument();
    });
  });

  describe("rail footer", () => {
    it("renders a Profile link pointing to /profile", () => {
      mockUsePathname.mockReturnValue("/");
      const { container } = renderRail({
        user: { email: "alice@example.com" },
        isAdmin: false,
      });

      const profileLink = within(getFooter(container)).getByRole("link", { name: /profile/i });
      expect(profileLink).toHaveAttribute("href", "/profile");
    });

    it("renders a Logout row in the footer as a SidebarMenuButton peer of Profile", () => {
      mockUsePathname.mockReturnValue("/");
      const { container } = renderRail({
        user: { email: "alice@example.com" },
        isAdmin: false,
      });

      // Using a SidebarMenuButton aligns the Logout row's left edge, gap, and height with Profile.
      const logoutBtn = within(getFooter(container)).getByRole("button", { name: /logout/i });
      expect(logoutBtn).toHaveAttribute("data-sidebar", "menu-button");
    });

    it("clicking the footer Logout row triggers sign-out", () => {
      mockUsePathname.mockReturnValue("/");
      const { container } = renderRail({
        user: { email: "alice@example.com" },
        isAdmin: false,
      });

      const logoutBtn = within(getFooter(container)).getByRole("button", { name: /logout/i });
      act(() => {
        fireEvent.click(logoutBtn);
      });

      expect(mockLogout).toHaveBeenCalledTimes(1);
    });

    it("keeps the Logout row mounted when the rail is collapsed (it collapses to an icon, not hidden)", () => {
      mockUsePathname.mockReturnValue("/");
      const { container } = renderRail(
        { user: { email: "alice@example.com" }, isAdmin: false },
        { defaultOpen: false },
      );

      expect(
        within(getFooter(container)).getByRole("button", { name: /logout/i }),
      ).toBeInTheDocument();
    });
  });

  describe("S6 — hover flyout (useRef-based timer guard)", () => {
    it("pointerEnter on a collapsed rail expands it (data-state flips to expanded)", () => {
      mockUsePathname.mockReturnValue("/");
      const { container } = renderRail(
        { user: { email: "u@example.com" }, isAdmin: false },
        { defaultOpen: false },
      );

      const wrapper = container.querySelector<HTMLElement>("[data-side='left']");
      if (!wrapper) throw new Error("[data-side='left'] sidebar wrapper not found");
      expect(wrapper).toHaveAttribute("data-state", "collapsed");

      const sidebar = container.querySelector("[data-sidebar='sidebar']");
      if (!sidebar) throw new Error("[data-sidebar='sidebar'] element not found");

      act(() => {
        fireEvent.pointerEnter(sidebar);
      });

      expect(wrapper).toHaveAttribute("data-state", "expanded");
    });

    it("clears the pending pointerLeave timer on unmount", () => {
      vi.useFakeTimers();
      try {
        mockUsePathname.mockReturnValue("/");
        const { unmount, container } = renderRail({
          user: { email: "u@example.com" },
          isAdmin: false,
        });

        const sidebar = container.querySelector("[data-sidebar='sidebar']");
        if (!sidebar) throw new Error("[data-sidebar='sidebar'] element not found");

        act(() => {
          fireEvent.pointerLeave(sidebar);
        });

        expect(vi.getTimerCount()).toBe(1);
        unmount();
        expect(vi.getTimerCount()).toBe(0);
      } finally {
        vi.useRealTimers();
      }
    });
  });
});
