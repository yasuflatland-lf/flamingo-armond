// @vitest-environment happy-dom
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import { HoverRevealDeleteButton } from "./hover-reveal-delete-button";

describe("<HoverRevealDeleteButton>", () => {
  it("fires onDelete when clicked", async () => {
    const user = userEvent.setup();
    const onDelete = vi.fn();
    render(<HoverRevealDeleteButton ariaLabel="Delete widget" onDelete={onDelete} />);

    await user.click(screen.getByRole("button", { name: "Delete widget" }));
    expect(onDelete).toHaveBeenCalledTimes(1);
  });

  it("disables the button (and blocks the click) when disabled is true", async () => {
    const user = userEvent.setup();
    const onDelete = vi.fn();
    render(<HoverRevealDeleteButton ariaLabel="Delete widget" onDelete={onDelete} disabled />);

    const btn = screen.getByRole("button", { name: "Delete widget" });
    expect(btn).toBeDisabled();
    await user.click(btn);
    expect(onDelete).not.toHaveBeenCalled();
  });
});
