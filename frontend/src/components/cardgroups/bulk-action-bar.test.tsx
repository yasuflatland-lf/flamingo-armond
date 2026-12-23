// @vitest-environment happy-dom
import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import { renderWithIntl } from "@/test/render-with-intl";
import { BulkActionBar } from "./bulk-action-bar";

describe("<BulkActionBar>", () => {
  it("deletes only after the confirm, then closes the dialog", async () => {
    const user = userEvent.setup();
    const onConfirm = vi.fn();
    renderWithIntl(
      <BulkActionBar count={2} limit={100} busy={false} onConfirm={onConfirm} onClear={vi.fn()} />,
    );

    await user.click(screen.getByRole("button", { name: "Delete selected" }));
    expect(onConfirm).not.toHaveBeenCalled();
    const dialog = screen.getByRole("alertdialog");
    await user.click(within(dialog).getByRole("button", { name: "Delete 2" }));

    expect(onConfirm).toHaveBeenCalledOnce();
    await waitFor(() => {
      expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument();
    });
  });

  it("clears the selection on Cancel", async () => {
    const user = userEvent.setup();
    const onClear = vi.fn();
    const onConfirm = vi.fn();
    renderWithIntl(
      <BulkActionBar count={2} limit={100} busy={false} onConfirm={onConfirm} onClear={onClear} />,
    );

    await user.click(screen.getByRole("button", { name: "Cancel" }));
    expect(onClear).toHaveBeenCalledOnce();
    expect(onConfirm).not.toHaveBeenCalled();
  });

  it("disables Delete while a delete is in flight", async () => {
    const user = userEvent.setup();
    const onConfirm = vi.fn();
    renderWithIntl(
      <BulkActionBar count={2} limit={100} busy onConfirm={onConfirm} onClear={vi.fn()} />,
    );

    const button = screen.getByRole("button", { name: "Delete selected" });
    expect(button).toBeDisabled();
    await user.click(button);
    expect(onConfirm).not.toHaveBeenCalled();
    expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument();
  });

  it("disables Delete and explains the limit when the selection exceeds it", () => {
    renderWithIntl(
      <BulkActionBar count={101} limit={100} busy={false} onConfirm={vi.fn()} onClear={vi.fn()} />,
    );

    expect(screen.getByRole("button", { name: "Delete selected" })).toBeDisabled();
    expect(screen.getByRole("status")).toHaveAttribute("data-testid", "cards-bulk-limit");
    expect(screen.getByTestId("cards-bulk-limit")).toHaveTextContent(
      "You can delete up to 100 cards at a time. Deselect some cards.",
    );
  });

  it("keeps Delete enabled at exactly the limit", () => {
    renderWithIntl(
      <BulkActionBar count={100} limit={100} busy={false} onConfirm={vi.fn()} onClear={vi.fn()} />,
    );

    expect(screen.getByRole("button", { name: "Delete selected" })).toBeEnabled();
    expect(screen.queryByTestId("cards-bulk-limit")).not.toBeInTheDocument();
  });
});
