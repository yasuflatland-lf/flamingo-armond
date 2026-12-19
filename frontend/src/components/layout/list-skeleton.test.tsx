// @vitest-environment happy-dom
import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { ListSkeleton, SkeletonRows } from "./list-skeleton";

describe("<SkeletonRows>", () => {
  it("renders a busy list with the provided aria-label and testId", () => {
    render(
      <SkeletonRows
        rowCount={4}
        ariaLabel="Loading cardgroups"
        testId="cardgroups-skeleton"
        renderRow={() => <div data-testid="row-body" />}
      />,
    );

    const list = screen.getByTestId("cardgroups-skeleton");
    expect(list.tagName).toBe("UL");
    expect(list).toHaveAttribute("aria-busy", "true");
    expect(list).toHaveAccessibleName("Loading cardgroups");
    expect(screen.getAllByTestId("row-body")).toHaveLength(4);
  });
});

describe("<ListSkeleton>", () => {
  it("renders a busy list with the provided aria-label and testId", () => {
    render(
      <ListSkeleton
        ariaLabel="Loading users"
        testId="admin-users-skeleton"
        renderRow={() => <div data-testid="row-body" />}
      />,
    );

    const list = screen.getByTestId("admin-users-skeleton");
    expect(list.tagName).toBe("UL");
    expect(list).toHaveAttribute("aria-busy", "true");
    expect(list).toHaveAccessibleName("Loading users");
  });

  it("renders five placeholder rows by default", () => {
    render(
      <ListSkeleton
        ariaLabel="Loading users"
        testId="admin-users-skeleton"
        renderRow={() => <div data-testid="row-body" />}
      />,
    );

    expect(screen.getAllByTestId("row-body")).toHaveLength(5);
    expect(screen.getByTestId("admin-users-skeleton").querySelectorAll("li")).toHaveLength(5);
  });

  it("renders the requested number of rows when rowCount is provided", () => {
    render(
      <ListSkeleton
        rowCount={3}
        ariaLabel="Loading roles"
        testId="admin-roles-skeleton"
        renderRow={() => <div data-testid="row-body" />}
      />,
    );

    expect(screen.getAllByTestId("row-body")).toHaveLength(3);
  });

  it("renders the default header (two title Skeletons + one search Skeleton) when no header is passed", () => {
    const { container } = render(
      <ListSkeleton
        ariaLabel="Loading users"
        testId="admin-users-skeleton"
        // The header occupies the only Skeletons outside the rows (renderRow has none).
        renderRow={() => <div />}
      />,
    );

    // Default header: two title Skeletons + one search Skeleton, all outside the <ul>.
    const headerSkeletons = container.querySelectorAll("main > div .animate-pulse");
    expect(headerSkeletons).toHaveLength(3);
  });

  it("renders a custom header in place of the default, emitting no default Skeletons", () => {
    const { container } = render(
      <ListSkeleton
        ariaLabel="Loading roles"
        testId="admin-roles-skeleton"
        header={<div data-testid="custom-header" />}
        renderRow={() => <div />}
      />,
    );

    expect(screen.getByTestId("custom-header")).toBeInTheDocument();
    // No default title/search Skeletons leak in alongside the custom header.
    expect(container.querySelectorAll(".animate-pulse")).toHaveLength(0);
  });

  it("renders the list inside a <main> landmark", () => {
    render(
      <ListSkeleton
        ariaLabel="Loading users"
        testId="admin-users-skeleton"
        renderRow={() => <div />}
      />,
    );

    const main = screen.getByTestId("admin-users-skeleton").closest("main");
    expect(main).not.toBeNull();
  });
});
