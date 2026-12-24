// @vitest-environment happy-dom
import { CombinedGraphQLErrors } from "@apollo/client/errors";
import { MockedProvider } from "@apollo/client/testing/react";
import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { GraphQLError } from "graphql";
import { describe, expect, it, vi } from "vitest";
import { renderWithIntl } from "@/test/render-with-intl";
import enMessages from "../../../messages/en.json";
import { CardForm } from "./card-form";

function renderForm(props: Partial<Parameters<typeof CardForm>[0]> = {}) {
  const submit = vi.fn().mockResolvedValue(undefined);
  renderWithIntl(
    <MockedProvider mocks={[]}>
      <CardForm
        mode={props.mode ?? "create"}
        defaultValues={props.defaultValues ?? { front: "", back: "" }}
        submit={props.submit ?? submit}
        submitLabel={props.submitLabel}
        submitting={props.submitting}
        error={props.error}
        validationError={props.validationError}
        onCancel={props.onCancel}
        onDirtyChange={props.onDirtyChange}
      />
    </MockedProvider>,
  );
  return { submit };
}

describe("<CardForm>", () => {
  it("renders front and back inputs with default values", () => {
    renderForm({ defaultValues: { front: "Dog", back: "Perro" } });
    expect(screen.getByDisplayValue("Dog")).toBeInTheDocument();
    expect(screen.getByDisplayValue("Perro")).toBeInTheDocument();
  });

  it("submitting empty front shows inline required error", async () => {
    const user = userEvent.setup();
    renderForm();

    const frontInput = screen.getByLabelText(/front/i);
    await user.click(frontInput);
    await user.tab();

    await waitFor(() => {
      expect(
        within(frontInput.parentElement as HTMLElement).getByText(enMessages.Validation.required),
      ).toBeInTheDocument();
    });
  });

  it("submitting empty back shows inline required error", async () => {
    const user = userEvent.setup();
    renderForm();

    const backInput = screen.getByLabelText(/back/i);
    await user.click(backInput);
    await user.tab();

    await waitFor(() => {
      expect(
        within(backInput.parentElement as HTMLElement).getByText(enMessages.Validation.required),
      ).toBeInTheDocument();
    });
  });

  it.each(["front", "back"])(
    "renders backend BAD_USER_INPUT field error under the %s field",
    (field) => {
      const gqlError = new GraphQLError("front already exists", {
        extensions: { code: "BAD_USER_INPUT", field },
      });
      const combinedError = new CombinedGraphQLErrors({ errors: [gqlError] });

      renderForm({
        defaultValues: { front: "duplicate", back: "something" },
        error: combinedError,
      });

      const input = screen.getByLabelText(new RegExp(field, "i"));
      expect(
        within(input.parentElement as HTMLElement).getByText(enMessages.Validation.rejected),
      ).toBeInTheDocument();
      expect(screen.queryByText("front already exists")).not.toBeInTheDocument();
      expect(screen.queryByRole("alert")).not.toBeInTheDocument();
    },
  );

  it("shows the not-found banner when the validation error names the id field", () => {
    renderForm({
      mode: "edit",
      validationError: { field: "id", message: enMessages.Validation.rejected },
      error: new Error("Network failure"),
    });

    expect(screen.getByRole("alert")).toHaveTextContent(enMessages.Errors.notFound);
    expect(screen.queryByText(enMessages.Validation.rejected)).not.toBeInTheDocument();
    expect(screen.queryByText(enMessages.Errors.network)).not.toBeInTheDocument();
  });

  it("shows the not-found banner when createCard is rejected with BAD_USER_INPUT on cardgroupId", () => {
    const gqlError = new GraphQLError("Missing cardgroup", {
      extensions: { code: "BAD_USER_INPUT", field: "cardgroupId" },
    });
    renderForm({ error: new CombinedGraphQLErrors({ errors: [gqlError] }) });

    expect(screen.getByRole("alert")).toHaveTextContent(enMessages.Errors.notFound);
    expect(screen.queryByText("Missing cardgroup")).not.toBeInTheDocument();
  });

  it("shows the add-failed banner when the backend rejects a field the form does not render", () => {
    const gqlError = new GraphQLError("Missing cardgroup", {
      extensions: { code: "BAD_USER_INPUT", field: "payload" },
    });
    renderForm({ error: new CombinedGraphQLErrors({ errors: [gqlError] }) });

    expect(screen.getByRole("alert")).toHaveTextContent("Add failed. Please try again.");
    expect(screen.queryByText("Missing cardgroup")).not.toBeInTheDocument();
  });

  it("shows the save-failed banner in edit mode for a field the form does not render", () => {
    const gqlError = new GraphQLError("Missing cardgroup", {
      extensions: { code: "BAD_USER_INPUT", field: "payload" },
    });
    renderForm({ mode: "edit", error: new CombinedGraphQLErrors({ errors: [gqlError] }) });

    expect(screen.getByRole("alert")).toHaveTextContent("Save failed. Please try again.");
    expect(screen.queryByText("Missing cardgroup")).not.toBeInTheDocument();
  });

  it("renders generic banner for a plain network Error", () => {
    const networkError = new Error("network down");
    renderForm({ defaultValues: { front: "x", back: "y" }, error: networkError });

    expect(screen.getByText(enMessages.Errors.network)).toBeInTheDocument();
    expect(screen.getByRole("alert")).toBeInTheDocument();
  });

  it("uses mode-based default label: Add in create mode", () => {
    renderForm({ mode: "create" });
    expect(screen.getByRole("button", { name: /^add$/i })).toBeInTheDocument();
  });

  it("uses mode-based default label: Save in edit mode", () => {
    renderForm({ mode: "edit", defaultValues: { front: "x", back: "y" } });
    expect(screen.getByRole("button", { name: /^save$/i })).toBeInTheDocument();
  });

  it("calls submit with front and back values", async () => {
    const user = userEvent.setup();
    const submit = vi.fn().mockResolvedValue(undefined);
    renderForm({ defaultValues: { front: "Cat", back: "Gato" }, submit });

    await user.click(screen.getByRole("button", { name: /^add$/i }));

    await waitFor(() => {
      expect(submit).toHaveBeenCalledWith({ front: "Cat", back: "Gato" });
    });
  });

  it("renders Cancel button when onCancel is provided", () => {
    const onCancel = vi.fn();
    renderForm({ onCancel });
    expect(screen.getByRole("button", { name: /cancel/i })).toBeInTheDocument();
  });

  it("calls onCancel when Cancel button is clicked", async () => {
    const user = userEvent.setup();
    const onCancel = vi.fn();
    renderForm({ onCancel });

    await user.click(screen.getByRole("button", { name: /cancel/i }));
    expect(onCancel).toHaveBeenCalledOnce();
  });

  it("disables submit button when submitting=true", () => {
    renderForm({ submitting: true });
    const btn = screen.getByRole("button", { name: /saving/i });
    expect(btn).toBeDisabled();
  });

  it("reports isDirty via onDirtyChange when a field is edited", async () => {
    const user = userEvent.setup();
    const onDirtyChange = vi.fn();
    renderForm({ onDirtyChange });

    expect(onDirtyChange).toHaveBeenLastCalledWith(false);

    await user.type(screen.getByLabelText(/front/i), "Dog");
    await waitFor(() => {
      expect(onDirtyChange).toHaveBeenLastCalledWith(true);
    });
  });
});
