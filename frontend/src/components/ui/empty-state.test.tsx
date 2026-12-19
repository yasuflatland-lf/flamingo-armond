// @vitest-environment happy-dom

import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { EmptyState } from "./empty-state";

describe("EmptyState", () => {
  it("renders the body copy", () => {
    render(<EmptyState body="Nothing here yet" />);
    expect(screen.getByText("Nothing here yet")).toBeInTheDocument();
  });

  it("renders the heading as a heading element when provided", () => {
    render(<EmptyState heading="All caught up" body="Come back later" />);
    expect(screen.getByRole("heading", { name: "All caught up" })).toBeInTheDocument();
  });

  it("defaults the heading to level 2", () => {
    render(<EmptyState heading="Nested" body="Body" />);
    expect(screen.getByRole("heading", { level: 2, name: "Nested" })).toBeInTheDocument();
  });

  it("renders the heading as h1 when headingLevel is 1", () => {
    render(<EmptyState headingLevel={1} heading="Full screen" body="Body" />);
    expect(screen.getByRole("heading", { level: 1, name: "Full screen" })).toBeInTheDocument();
  });

  it("renders no heading element when heading is omitted", () => {
    render(<EmptyState body="Body only" />);
    expect(screen.queryByRole("heading")).toBeNull();
  });

  it("renders the icon and action slots when provided", () => {
    render(
      <EmptyState
        icon={<svg aria-label="spark" role="img" />}
        heading="Welcome"
        body="Get started"
        actions={<button type="button">Browse</button>}
      />,
    );
    expect(screen.getByLabelText("spark")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Browse" })).toBeInTheDocument();
  });

  it("renders no action wrapper when actions is omitted", () => {
    render(<EmptyState heading="Done" body="Nothing to do" />);
    expect(screen.queryByRole("button")).toBeNull();
  });

  it("exposes the container via testId", () => {
    render(<EmptyState body="Empty" testId="my-empty" />);
    expect(screen.getByTestId("my-empty")).toBeInTheDocument();
  });
});
