// @vitest-environment happy-dom

import { screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeAll, describe, expect, it, vi } from "vitest";
import { renderWithIntl } from "@/test/render-with-intl";
import enMessages from "../../../../messages/en.json";
import { LanguageSwitcher } from "./language-switcher";

// Project policy keeps native language names in message catalogs.
const japaneseLabel = enMessages.Language.ja;

const setUserLocale = vi.hoisted(() => vi.fn());

vi.mock("@/i18n/locale-actions", () => ({
  setUserLocale,
}));

// Radix Select needs pointer capture and scrolling APIs to open on click.
beforeAll(() => {
  if (!Element.prototype.hasPointerCapture) {
    Element.prototype.hasPointerCapture = () => false;
  }
  if (!Element.prototype.setPointerCapture) {
    Element.prototype.setPointerCapture = () => {};
  }
  if (!Element.prototype.releasePointerCapture) {
    Element.prototype.releasePointerCapture = () => {};
  }
  if (!Element.prototype.scrollIntoView) {
    Element.prototype.scrollIntoView = () => {};
  }
});

describe("LanguageSwitcher", () => {
  it("renders the Language label and the current locale value", () => {
    renderWithIntl(<LanguageSwitcher />);

    expect(screen.getByText("Language")).toBeInTheDocument();
    expect(screen.getByRole("combobox", { name: /language/i })).toBeInTheDocument();
    expect(screen.getByText("English")).toBeInTheDocument();
  });

  it("calls setUserLocale('ja') when the Japanese option is selected", async () => {
    const user = userEvent.setup();
    renderWithIntl(<LanguageSwitcher />);

    await user.click(screen.getByRole("combobox", { name: /language/i }));

    const japaneseOption = await screen.findByRole("option", { name: japaneseLabel });
    await user.click(japaneseOption);

    await waitFor(() => {
      expect(setUserLocale).toHaveBeenCalledWith("ja");
    });
  });
});
