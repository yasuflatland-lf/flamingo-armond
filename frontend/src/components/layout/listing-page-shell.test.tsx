// @vitest-environment happy-dom
import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { ListingPageShell } from "./listing-page-shell";

describe("<ListingPageShell>", () => {
  it("renders the title as a top-level heading and the children body", () => {
    render(
      <ListingPageShell title="Users">
        <div data-testid="body">body</div>
      </ListingPageShell>,
    );

    expect(screen.getByRole("heading", { level: 1, name: "Users" })).toBeInTheDocument();
    expect(screen.getByTestId("body")).toBeInTheDocument();
  });

  it("renders the description below the title when provided", () => {
    render(
      <ListingPageShell title="Users" description="Manage users and their roles.">
        <div />
      </ListingPageShell>,
    );

    expect(screen.getByText("Manage users and their roles.")).toBeInTheDocument();
  });

  it("does not render a description block when description is omitted", () => {
    const { container } = render(
      <ListingPageShell title="Users">
        <div />
      </ListingPageShell>,
    );

    const descriptions = container.querySelectorAll(".text-muted-foreground");
    expect(descriptions.length).toBe(0);
  });

  it("renders the toolbar slot between the header row and the body", () => {
    render(
      <ListingPageShell title="Users" toolbar={<input type="search" aria-label="Search users" />}>
        <div data-testid="body">body</div>
      </ListingPageShell>,
    );

    const toolbarWrapper = screen.getByLabelText("Search users").closest('[data-slot="toolbar"]');
    expect(toolbarWrapper).not.toBeNull();
  });

  it("does not render the toolbar wrapper when toolbar is omitted", () => {
    const { container } = render(
      <ListingPageShell title="Users">
        <div />
      </ListingPageShell>,
    );

    expect(container.querySelector('[data-slot="toolbar"]')).toBeNull();
  });

  it("renders the count as a static label next to the title", () => {
    render(
      <ListingPageShell title="Users" count={42}>
        <div />
      </ListingPageShell>,
    );

    const count = screen.getByText("42");
    expect(count.tagName).toBe("SPAN");
  });

  it("renders countLabel inside the pill when provided", () => {
    render(
      <ListingPageShell title="Users" count={42} countLabel="42 total">
        <div />
      </ListingPageShell>,
    );

    const pill = screen.getByText("42 total");
    expect(pill.tagName).toBe("SPAN");
    // The bare number is replaced by the label, not shown alongside it.
    expect(screen.queryByText("42")).toBeNull();
  });

  it("does not render the count pill when count is omitted", () => {
    render(
      <ListingPageShell title="Users">
        <div />
      </ListingPageShell>,
    );

    const heading = screen.getByRole("heading", { level: 1, name: "Users" });
    expect(heading.parentElement?.querySelector(".rounded-full")).toBeNull();
  });
});
