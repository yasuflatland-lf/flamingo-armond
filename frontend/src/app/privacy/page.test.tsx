// @vitest-environment happy-dom
import { render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";

vi.mock("next-intl/server", () => ({
  getLocale: vi.fn(async () => "en"),
}));

import { getLocale } from "next-intl/server";
import { PRIVACY_EN, PRIVACY_JA } from "./content";
import PrivacyPage, { generateMetadata } from "./page";

describe("PrivacyPage", () => {
  it("en locale: renders Privacy Policy heading", async () => {
    const jsx = await PrivacyPage();
    render(jsx);

    expect(screen.getByRole("heading", { level: 1, name: "Privacy Policy" })).toBeInTheDocument();
  });

  it("en locale: renders intro paragraph", async () => {
    const jsx = await PrivacyPage();
    render(jsx);

    expect(screen.getByText(/your privacy is important to us/i)).toBeInTheDocument();
  });

  it("en locale: renders every section heading in order", async () => {
    const jsx = await PrivacyPage();
    render(jsx);

    expect(
      screen.getAllByRole("heading", { level: 2 }).map((heading) => heading.textContent),
    ).toEqual(PRIVACY_EN.sections.map((section) => section.title));
  });

  it("en locale: states that administrators can read account content", async () => {
    const jsx = await PrivacyPage();
    render(jsx);

    expect(
      screen.getByText(
        /Administrators of the Service can read the cardgroups, flashcards, and learning data of every account in order to operate and support the Service\./,
      ),
    ).toBeInTheDocument();
  });

  it("en locale: renders back-to-login link pointing to /login", async () => {
    const jsx = await PrivacyPage();
    render(jsx);

    const link = screen.getByRole("link", { name: /back to login/i });
    expect(link).toBeInTheDocument();
    expect(link).toHaveAttribute("href", "/login");
  });

  it("ja locale: renders Japanese heading and intro", async () => {
    vi.mocked(getLocale).mockResolvedValueOnce("ja");

    const jsx = await PrivacyPage();
    render(jsx);

    expect(
      screen.getByRole("heading", { level: 1, name: "プライバシーポリシー" }),
    ).toBeInTheDocument();
    expect(screen.getByText(/お客様のプライバシーは私たちにとって重要です/)).toBeInTheDocument();
  });

  it("ja locale: renders Japanese back link", async () => {
    vi.mocked(getLocale).mockResolvedValueOnce("ja");

    const jsx = await PrivacyPage();
    render(jsx);

    expect(screen.getByRole("link", { name: /ログインに戻る/ })).toBeInTheDocument();
  });

  it("ja locale: states that administrators can read account content", async () => {
    vi.mocked(getLocale).mockResolvedValueOnce("ja");

    const jsx = await PrivacyPage();
    render(jsx);

    expect(
      screen.getByText(
        /本サービスの管理者は、運営およびサポートのために、すべてのアカウントのカードグループ、フラッシュカードおよび学習データを閲覧できます。/,
      ),
    ).toBeInTheDocument();
  });

  it("en and ja show the same last-updated date", () => {
    const enDate = new Date(`${PRIVACY_EN.lastUpdated.replace("Last updated: ", "")} UTC`);
    const enDateParts = [enDate.getUTCFullYear(), enDate.getUTCMonth() + 1, enDate.getUTCDate()];
    const jaDateParts = PRIVACY_JA.lastUpdated
      .match(/^最終更新日：(\d{4})年(\d{1,2})月(\d{1,2})日$/)
      ?.slice(1)
      .map(Number);

    expect(jaDateParts).toEqual(enDateParts);
    expect(enDateParts).not.toEqual([2026, 6, 12]);
  });

  it("generateMetadata en: title is Privacy Policy", async () => {
    const meta = await generateMetadata();
    expect(meta.title).toBe("Privacy Policy");
  });

  it("generateMetadata ja: title is プライバシーポリシー", async () => {
    vi.mocked(getLocale).mockResolvedValueOnce("ja");
    const meta = await generateMetadata();
    expect(meta.title).toBe("プライバシーポリシー");
  });
});
