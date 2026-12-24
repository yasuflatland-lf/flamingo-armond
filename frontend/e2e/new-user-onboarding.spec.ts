import { randomUUID } from "node:crypto";
import { expect, test } from "@playwright/test";
import { assertNoPublishedMasters, loginAs, seedUser } from "./_auth";

const runId = randomUUID().slice(0, 8);
const newcomer = {
  email: `new-onboarding-${runId}@example.test`,
  password: "e2e-password",
};
const cardgroupName = `E2E onboarding ${runId}`;
const UUID_RE = /^[0-9a-f-]{36}$/;

test.describe
  .serial("new user onboarding", () => {
    // The header add button is mobile-only.
    // Playwright forbids the full device descriptor's defaultBrowserType inside describe.
    test.use({ viewport: { width: 390, height: 844 } });

    test.beforeAll(async () => {
      await assertNoPublishedMasters();
      await seedUser({
        email: newcomer.email,
        password: newcomer.password,
        role: "general",
        displayName: "E2E New User",
      });
    });

    test("welcome page → create cardgroup → nav-header '+' opens inline Add card sheet", async ({
      context,
      page,
    }) => {
      await loginAs(context, newcomer);

      await page.goto("/");
      await page.waitForURL("**/cardgroups/new?welcome=1", { timeout: 10_000 });
      // The redirect can briefly leave two copies of the welcome page mounted after waitForURL (#1183).
      const welcomeHeading = page.locator("#welcome-heading");
      await expect(welcomeHeading).toHaveCount(1);
      await expect(welcomeHeading).toBeVisible();

      const nameInput = page.locator('input[name="name"]');
      await expect(nameInput).toHaveCount(1);
      await nameInput.fill(cardgroupName);

      const submitButton = page.getByTestId("cardgroup-form-submit");
      await expect(submitButton).toHaveCount(1);
      await submitButton.click();
      await page.waitForURL(/\/cardgroups\/[0-9a-f-]{36}\/edit$/, { timeout: 15_000 });
      const newCardgroupId = page.url().split("/").slice(-2, -1)[0] ?? "";
      expect(newCardgroupId).toMatch(UUID_RE);
      await expect(page.getByRole("heading", { name: cardgroupName })).toBeVisible();

      await page.getByTestId("header-add-menu-trigger").click();
      await page.getByTestId("header-add-card").click();

      await expect(page.locator('input[name="front"]')).toBeVisible();

      expect(page.url()).toMatch(/\/cardgroups\/[0-9a-f-]{36}\/edit$/);
    });
  });
