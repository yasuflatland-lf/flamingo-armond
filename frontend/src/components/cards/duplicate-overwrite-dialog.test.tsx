// @vitest-environment happy-dom
import { screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import { describe, expect, it } from "vitest";
import { renderWithIntl } from "@/test/render-with-intl";
import { DuplicateOverwriteDialog } from "./duplicate-overwrite-dialog";

const duplicate = {
  existingCardId: "card-1",
  existingBack: "Old answer",
  attemptedFront: "Hello",
  attemptedBack: "New answer",
};

function Harness() {
  const [open, setOpen] = useState(true);
  const [error, setError] = useState<string | null>(null);
  return open ? (
    <DuplicateOverwriteDialog
      duplicate={duplicate}
      onConfirm={() => setError("Could not overwrite")}
      onCancel={() => setOpen(false)}
      loading={false}
      error={error}
    />
  ) : null;
}

describe("<DuplicateOverwriteDialog>", () => {
  it("shows both answers and uses a destructive confirm button", () => {
    renderWithIntl(<Harness />);
    const dialog = within(screen.getByRole("alertdialog"));

    expect(dialog.getByText("Old answer")).toBeInTheDocument();
    expect(dialog.getByText("New answer")).toBeInTheDocument();
    expect(dialog.getByRole("button", { name: "Overwrite" })).toHaveClass("bg-destructive");
  });

  it("stays open with the failure message after confirmation", async () => {
    renderWithIntl(<Harness />);
    const user = userEvent.setup();

    await user.click(screen.getByRole("button", { name: "Overwrite" }));

    const dialog = within(screen.getByRole("alertdialog"));
    expect(dialog.getByRole("alert")).toHaveTextContent("Could not overwrite");
    expect(dialog.getByRole("button", { name: "Overwrite" })).toBeEnabled();
  });
});
