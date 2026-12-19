// @vitest-environment happy-dom
import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { DetailPageHeader } from "./detail-page-header";

describe("DetailPageHeader", () => {
  it("renders an inline back link with an sr-only label and the title", () => {
    render(
      <DetailPageHeader
        backHref="/admin/masters"
        backLabel="Back to list"
        title="Advanced Cards"
      />,
    );
    const back = screen.getByRole("link", { name: "Back to list" });
    expect(back).toHaveAttribute("href", "/admin/masters");
    expect(screen.getByRole("heading", { level: 1, name: "Advanced Cards" })).toBeInTheDocument();
  });

  it("renders meta, actions, and children slots when provided", () => {
    render(
      <DetailPageHeader
        backHref="/x"
        backLabel="back"
        title="T"
        meta={<span data-testid="meta-slot">meta</span>}
        actions={
          <button type="button" data-testid="actions-slot">
            a
          </button>
        }
      >
        <p data-testid="children-slot">hint</p>
      </DetailPageHeader>,
    );
    expect(screen.getByTestId("meta-slot")).toBeInTheDocument();
    expect(screen.getByTestId("actions-slot")).toBeInTheDocument();
    expect(screen.getByTestId("children-slot")).toBeInTheDocument();
  });

  it("renders the status slot below the title (after it in document order)", () => {
    const { container } = render(
      <DetailPageHeader
        backHref="/x"
        backLabel="back"
        title="Advanced Cards"
        status={<span data-testid="status-slot">Published</span>}
      />,
    );
    expect(screen.getByTestId("status-slot")).toBeInTheDocument();
    // querySelectorAll returns matches in document order: the title precedes the
    // status indicator, so the status renders one tier below the title.
    const ordered = Array.from(container.querySelectorAll('h1, [data-testid="status-slot"]'));
    expect(ordered[0]?.tagName.toLowerCase()).toBe("h1");
    expect(ordered[1]?.getAttribute("data-testid")).toBe("status-slot");
  });
});
