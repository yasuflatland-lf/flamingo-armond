// @vitest-environment happy-dom

import { screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { renderWithIntl } from "@/test/render-with-intl";
import { type AdminMasterListItem, AdminMasterRow } from "./admin-master-row";

const BASE: AdminMasterListItem = {
  id: "m-1",
  name: "Spanish A1",
  description: null,
  isDefaultStarter: false,
  sortOrder: 0,
  status: "DRAFT",
  cardCount: 42,
};

function renderRow(master: AdminMasterListItem) {
  renderWithIntl(
    <ul>
      <AdminMasterRow master={master} />
    </ul>,
  );
}

describe("AdminMasterRow", () => {
  it("shows the name, card count, and the Draft status badge", () => {
    renderRow(BASE);
    expect(screen.getByText("Spanish A1")).toBeInTheDocument();
    expect(screen.getByText("42 cards")).toBeInTheDocument();
    const badge = screen.getByTestId("master-row-status-badge");
    expect(badge).toHaveTextContent("Draft");
  });

  it("shows the Published status badge for a PUBLISHED master", () => {
    renderRow({ ...BASE, status: "PUBLISHED" });
    const badge = screen.getByTestId("master-row-status-badge");
    expect(badge).toHaveTextContent("Published");
  });

  it("links the whole row to the edit route", () => {
    renderRow(BASE);
    const link = screen.getByRole("link", { name: /edit spanish a1/i });
    expect(link).toHaveAttribute("href", "/admin/masters/m-1/edit");
  });
});
