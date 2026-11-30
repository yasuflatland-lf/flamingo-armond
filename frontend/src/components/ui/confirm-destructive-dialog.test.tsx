// @vitest-environment happy-dom
import { screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import { expect, it, vi } from "vitest";
import { renderWithIntl } from "@/test/render-with-intl";
import { Button } from "./button";
import { ConfirmDestructiveDialog } from "./confirm-destructive-dialog";

const props = {
  open: true,
  title: "Delete deck",
  description: "Confirm deletion",
  confirmLabel: "Delete",
  onConfirm: vi.fn(),
  onOpenChange: vi.fn(),
};

it("reserves the destructive fill for confirm and leaves closing to the caller", async () => {
  renderWithIntl(<ConfirmDestructiveDialog {...props} />);
  const confirm = screen.getByRole("button", { name: "Delete" });
  expect(confirm).toHaveClass("bg-destructive");
  expect(screen.getByRole("button", { name: "Cancel" })).toHaveClass(
    "border-input",
    "bg-background",
  );
  await userEvent.setup().click(confirm);
  expect(props.onConfirm).toHaveBeenCalledOnce();
  expect(props.onOpenChange).not.toHaveBeenCalled();
});

it.each([true, false])(
  "gates confirmation and disables cancellation only while pending (%s)",
  (pending) => {
    renderWithIntl(
      <ConfirmDestructiveDialog {...props} pending={pending} confirmDisabled={!pending} />,
    );
    expect(screen.getByRole("button", { name: "Delete" })).toBeDisabled();
    expect(screen.getByRole("button", { name: "Cancel" })).toHaveProperty("disabled", pending);
  },
);

it("places the identified error after the body and before the footer", () => {
  renderWithIntl(
    <ConfirmDestructiveDialog
      {...props}
      error="Try again"
      testIds={{ content: "dialog", error: "error", cancel: "cancel", confirm: "confirm" }}
    >
      <p>Details</p>
    </ConfirmDestructiveDialog>,
  );
  expect(screen.getByRole("alertdialog")).toBe(screen.getByTestId("dialog"));
  const error = screen.getByRole("alert");
  expect(error).toBe(screen.getByTestId("error"));
  expect(error).toHaveTextContent("Try again");
  expect(screen.getByText("Details")).toAppearBefore(error);
  expect(error).toAppearBefore(screen.getByTestId("cancel"));
  expect(screen.getByRole("button", { name: "Cancel" })).toBe(screen.getByTestId("cancel"));
  expect(screen.getByRole("button", { name: "Delete" })).toBe(screen.getByTestId("confirm"));
});

function Harness() {
  const [open, setOpen] = useState(false);
  return (
    <ConfirmDestructiveDialog
      {...props}
      open={open}
      onOpenChange={setOpen}
      trigger={<Button variant="destructiveOutline">Remove deck</Button>}
    />
  );
}

it("opens from an optional trigger and closes on cancel", async () => {
  renderWithIntl(<Harness />);
  const user = userEvent.setup();
  await user.click(screen.getByRole("button", { name: "Remove deck" }));
  await user.click(screen.getByRole("button", { name: "Cancel" }));
  expect(screen.queryByRole("alertdialog")).toBeNull();
});
