// @vitest-environment happy-dom
import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { ErrorBanner } from "./error-banner";

describe("ErrorBanner", () => {
  it("defaults role to alert", () => {
    render(<ErrorBanner>boom</ErrorBanner>);
    expect(screen.getByRole("alert")).toBeInTheDocument();
  });

  it("allows the caller to override the default role", () => {
    render(<ErrorBanner role="status">boom</ErrorBanner>);
    expect(screen.getByRole("status")).toBeInTheDocument();
    expect(screen.queryByRole("alert")).toBeNull();
  });
});
