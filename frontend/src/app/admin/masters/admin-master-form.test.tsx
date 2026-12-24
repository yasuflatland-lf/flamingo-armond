// @vitest-environment happy-dom

import { screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import { renderWithIntl } from "@/test/render-with-intl";
import enMessages from "../../../../messages/en.json";
import { AdminMasterForm } from "./admin-master-form";
import type { AdminMasterListItem } from "./admin-master-row";

const EXISTING: AdminMasterListItem = {
  id: "m-1",
  name: "Spanish A1",
  description: "Beginner",
  isDefaultStarter: false,
  sortOrder: 5,
  status: "DRAFT",
  cardCount: 10,
};

describe("AdminMasterForm", () => {
  it("renders the four editable fields in create mode", () => {
    renderWithIntl(<AdminMasterForm mode="create" submitting={false} submit={vi.fn()} />);
    for (const id of ["name", "description", "isDefaultStarter", "sortOrder"]) {
      expect(screen.getByTestId(`master-field-${id}`)).toBeInTheDocument();
    }
  });

  it("blocks submit when the name is empty", async () => {
    const submit = vi.fn();
    const user = userEvent.setup();
    renderWithIntl(<AdminMasterForm mode="create" submitting={false} submit={submit} />);
    await user.click(screen.getByTestId("master-form-submit"));
    expect(submit).not.toHaveBeenCalled();
  });

  it("submits trimmed values in create mode", async () => {
    const submit = vi.fn().mockResolvedValue(undefined);
    const user = userEvent.setup();
    renderWithIntl(<AdminMasterForm mode="create" submitting={false} submit={submit} />);
    await user.type(screen.getByTestId("master-field-name"), "  New Deck  ");
    await user.type(screen.getByTestId("master-field-sortOrder"), "7");
    await user.click(screen.getByTestId("master-form-submit"));
    await waitFor(() => expect(submit).toHaveBeenCalledTimes(1));
    const firstCallArg = submit.mock.calls[0]?.[0];
    expect(firstCallArg).toMatchObject({ name: "New Deck", sortOrder: 7 });
  });

  it("trims name and description like Go strings.TrimSpace on submit", async () => {
    const submit = vi.fn().mockResolvedValue(undefined);
    const user = userEvent.setup();
    renderWithIntl(<AdminMasterForm mode="create" submitting={false} submit={submit} />);
    await user.type(screen.getByTestId("master-field-name"), "\uFEFFa");
    await user.type(screen.getByTestId("master-field-description"), "\u0085");
    await user.click(screen.getByTestId("master-form-submit"));
    await waitFor(() => expect(submit).toHaveBeenCalledTimes(1));
    expect(submit.mock.calls[0]?.[0]).toMatchObject({ name: "\uFEFFa", description: null });
  });

  it("shows the sort order error and blocks submit when sortOrder is not a whole number", async () => {
    const submit = vi.fn();
    const user = userEvent.setup();
    renderWithIntl(<AdminMasterForm mode="create" submitting={false} submit={submit} />);
    await user.type(screen.getByTestId("master-field-name"), "Deck");
    await user.type(screen.getByTestId("master-field-sortOrder"), "1.5");
    await user.click(screen.getByTestId("master-form-submit"));
    expect(await screen.findByText(/whole number/)).toBeInTheDocument();
    expect(submit).not.toHaveBeenCalled();
  });

  it("blocks submit when sortOrder exceeds int32", async () => {
    const submit = vi.fn();
    const user = userEvent.setup();
    renderWithIntl(<AdminMasterForm mode="create" submitting={false} submit={submit} />);
    await user.type(screen.getByTestId("master-field-name"), "Deck");
    await user.type(screen.getByTestId("master-field-sortOrder"), "2147483648");
    await user.click(screen.getByTestId("master-form-submit"));
    expect(submit).not.toHaveBeenCalled();
  });

  it("prefills edit mode fields", () => {
    renderWithIntl(
      <AdminMasterForm mode="edit" master={EXISTING} submitting={false} submit={vi.fn()} />,
    );
    expect(screen.getByTestId("master-field-name")).toHaveValue("Spanish A1");
  });

  it("collapses empty optional fields to null and empty sortOrder to null", async () => {
    const submit = vi.fn().mockResolvedValue(undefined);
    const user = userEvent.setup();
    renderWithIntl(<AdminMasterForm mode="create" submitting={false} submit={submit} />);
    await user.type(screen.getByTestId("master-field-name"), "Only Name");
    await user.click(screen.getByTestId("master-form-submit"));
    await waitFor(() => expect(submit).toHaveBeenCalledTimes(1));
    expect(submit.mock.calls[0]?.[0]).toMatchObject({
      name: "Only Name",
      description: null,
      sortOrder: null,
      isDefaultStarter: false,
    });
  });

  it("sends an empty string to clear a stored description in edit mode", async () => {
    const submit = vi.fn().mockResolvedValue(undefined);
    const user = userEvent.setup();
    renderWithIntl(
      <AdminMasterForm mode="edit" master={EXISTING} submitting={false} submit={submit} />,
    );
    await user.clear(screen.getByTestId("master-field-description"));
    await user.click(screen.getByTestId("master-form-submit"));
    await waitFor(() => expect(submit).toHaveBeenCalledTimes(1));
    expect(submit.mock.calls[0]?.[0]).toMatchObject({ description: "" });
  });

  it("keeps an unset description null in edit mode", async () => {
    const submit = vi.fn().mockResolvedValue(undefined);
    const user = userEvent.setup();
    renderWithIntl(
      <AdminMasterForm
        mode="edit"
        master={{ ...EXISTING, description: null }}
        submitting={false}
        submit={submit}
      />,
    );
    await user.click(screen.getByTestId("master-form-submit"));
    await waitFor(() => expect(submit).toHaveBeenCalledTimes(1));
    expect(submit.mock.calls[0]?.[0]).toMatchObject({ description: null });
  });

  it("surfaces a field validation error from the parent", () => {
    renderWithIntl(
      <AdminMasterForm
        mode="edit"
        master={EXISTING}
        submitting={false}
        submit={vi.fn()}
        validationError={{ field: "name", message: enMessages.Validation.rejected }}
      />,
    );
    expect(screen.getByText(enMessages.Validation.rejected)).toBeInTheDocument();
  });
});
