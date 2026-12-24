// @vitest-environment happy-dom
import { screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { renderWithIntl } from "@/test/render-with-intl";
import { AppleInstallHint } from "./apple-install-hint";

const DISMISSED_KEY = "pwa-ios-install-hint-dismissed";

const IOS_UA =
  "Mozilla/5.0 (iPhone; CPU iPhone OS 17_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.0 Mobile/15E148 Safari/604.1";
const DESKTOP_UA =
  "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36";

beforeEach(() => {
  Object.defineProperty(navigator, "standalone", {
    value: undefined,
    writable: true,
    configurable: true,
  });
});

afterEach(() => {
  localStorage.clear();
  vi.restoreAllMocks();
});

function mockUserAgent(ua: string) {
  Object.defineProperty(navigator, "userAgent", {
    value: ua,
    writable: true,
    configurable: true,
  });
}

function mockMatchMedia(matches: boolean) {
  Object.defineProperty(window, "matchMedia", {
    writable: true,
    configurable: true,
    value: (query: string) => ({
      matches,
      media: query,
      onchange: null,
      addEventListener: () => {},
      removeEventListener: () => {},
      dispatchEvent: () => false,
      addListener: () => {},
      removeListener: () => {},
    }),
  });
}

describe("<AppleInstallHint>", () => {
  describe("on an iOS device, non-standalone, not dismissed", () => {
    beforeEach(() => {
      mockUserAgent(IOS_UA);
      mockMatchMedia(false);
      localStorage.removeItem(DISMISSED_KEY);
    });

    it("renders the install banner with 'Add to Home Screen' copy", async () => {
      renderWithIntl(<AppleInstallHint />);
      const hint = await screen.findByLabelText("Install hint");
      expect(hint).toBeInTheDocument();
      expect(screen.getByText(/Add to Home Screen/i)).toBeInTheDocument();
    });

    it("renders the 'Install flamingo' heading", async () => {
      renderWithIntl(<AppleInstallHint />);
      await screen.findByText("Install flamingo");
    });

    it("hides the banner and sets localStorage when dismiss is clicked", async () => {
      const user = userEvent.setup();
      renderWithIntl(<AppleInstallHint />);

      const btn = await screen.findByRole("button", {
        name: "Dismiss install hint",
      });
      await user.click(btn);

      expect(screen.queryByLabelText("Install hint")).not.toBeInTheDocument();

      expect(localStorage.getItem(DISMISSED_KEY)).toBe("true");
    });
  });

  describe("shows the hint only on iOS when not installed and not dismissed (all 16 combinations)", () => {
    const flags = [false, true];
    const states = flags.flatMap((ios) =>
      flags.flatMap((matches) =>
        [true, undefined].flatMap((standalone) =>
          flags.map((dismissed) => ({ ios, matches, standalone, dismissed })),
        ),
      ),
    );

    it.each(states)(
      "ios=$ios matches=$matches standalone=$standalone dismissed=$dismissed",
      ({ ios, matches, standalone, dismissed }) => {
        mockUserAgent(ios ? IOS_UA : DESKTOP_UA);
        mockMatchMedia(matches);
        Object.defineProperty(navigator, "standalone", { value: standalone });
        if (dismissed) localStorage.setItem(DISMISSED_KEY, "true");
        else localStorage.removeItem(DISMISSED_KEY);

        renderWithIntl(<AppleInstallHint />);
        expect(screen.queryByLabelText("Install hint") !== null).toBe(
          ios && !matches && standalone !== true && !dismissed,
        );
      },
    );
  });
});
