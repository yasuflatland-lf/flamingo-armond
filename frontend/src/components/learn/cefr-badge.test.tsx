// @vitest-environment happy-dom
import { render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { CefrLevel } from "@/generated/graphql";
import { CefrBadge } from "./cefr-badge";

const LEVEL_TO_BAND = [
  { level: "A1", bg: "bg-cefr-a", fg: "text-cefr-a-foreground" },
  { level: "A2", bg: "bg-cefr-a", fg: "text-cefr-a-foreground" },
  { level: "B1", bg: "bg-cefr-b", fg: "text-cefr-b-foreground" },
  { level: "B2", bg: "bg-cefr-b", fg: "text-cefr-b-foreground" },
  { level: "C1", bg: "bg-cefr-c", fg: "text-cefr-c-foreground" },
  { level: "C2", bg: "bg-cefr-c", fg: "text-cefr-c-foreground" },
] as const;

describe("<CefrBadge>", () => {
  for (const { level, bg, fg } of LEVEL_TO_BAND) {
    it(`maps ${level} to the correct band with matching foreground`, () => {
      render(<CefrBadge level={level} />);
      const el = screen.getByLabelText(`CEFR level ${level}`);
      expect(el).toHaveClass(bg, fg);
    });
  }

  it("renders nothing when the level is null", () => {
    render(<CefrBadge level={null} />);
    expect(screen.queryByLabelText(/CEFR level/)).toBeNull();
  });

  it("renders nothing when the level is undefined (defensive == null guard)", () => {
    render(<CefrBadge level={undefined as unknown as null} />);
    expect(screen.queryByLabelText(/CEFR level/)).toBeNull();
  });

  it("suppresses the badge and warns for an out-of-union runtime level", () => {
    const warn = vi.spyOn(console, "warn").mockImplementation(() => {});

    render(<CefrBadge level={"D1" as unknown as CefrLevel} />);

    expect(screen.queryByLabelText(/CEFR level/)).toBeNull();
    expect(warn).toHaveBeenCalledWith(expect.stringContaining("D1"));

    warn.mockRestore();
  });

  it("exposes the exact accessible name for the level", () => {
    render(<CefrBadge level="B2" />);
    const el = screen.getByLabelText("CEFR level B2");
    expect(el).toHaveAccessibleName("CEFR level B2");
  });

  it("carries role=img so the aria-label is reliably announced", () => {
    render(<CefrBadge level="B2" />);
    const el = screen.getByLabelText("CEFR level B2");
    expect(el).toHaveAttribute("role", "img");
  });

  it("is non-interactive: no tabindex and no button role", () => {
    render(<CefrBadge level="A1" />);
    const el = screen.getByLabelText("CEFR level A1");
    expect(el).not.toHaveAttribute("tabindex");
    expect(el).not.toHaveAttribute("role", "button");
    expect(screen.queryByRole("button")).toBeNull();
  });
});

afterEach(() => {
  vi.restoreAllMocks();
});
