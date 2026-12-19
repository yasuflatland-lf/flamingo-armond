// @vitest-environment happy-dom
import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { ErrorBanner } from "./error-banner";

describe("ErrorBanner", () => {
  it("renders its children", () => {
    render(<ErrorBanner>Something went wrong</ErrorBanner>);
    expect(screen.getByText("Something went wrong")).toBeInTheDocument();
  });

  it("defaults role to alert", () => {
    render(<ErrorBanner>boom</ErrorBanner>);
    expect(screen.getByRole("alert")).toBeInTheDocument();
  });

  it("forwards arbitrary DOM props such as data-testid", () => {
    render(<ErrorBanner data-testid="my-banner">boom</ErrorBanner>);
    expect(screen.getByTestId("my-banner")).toBeInTheDocument();
  });

  it("allows the caller to override the default role", () => {
    render(<ErrorBanner role="status">boom</ErrorBanner>);
    expect(screen.getByRole("status")).toBeInTheDocument();
    expect(screen.queryByRole("alert")).toBeNull();
  });
});
