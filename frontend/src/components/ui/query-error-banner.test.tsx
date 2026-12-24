// @vitest-environment happy-dom
import { screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import { renderWithIntl } from "@/test/render-with-intl";
import enMessages from "../../../messages/en.json";
import { QueryErrorBanner } from "./query-error-banner";

const COPY = {
  viewForbidden: "You do not have permission to view this page.",
  sessionExpired: "Your session has expired.",
  signInAgain: "Please sign in again.",
  retry: "Retry",
};

describe("<QueryErrorBanner>", () => {
  it("renders nothing when kind is null", () => {
    const { container } = renderWithIntl(
      <QueryErrorBanner kind={null} onRetry={vi.fn()} copy={COPY} testId="query-error" />,
    );
    expect(container).toBeEmptyDOMElement();
  });

  it("renders the forbidden copy without a Retry button for the forbidden kind", () => {
    renderWithIntl(
      <QueryErrorBanner
        kind={{ kind: "forbidden" }}
        onRetry={vi.fn()}
        copy={COPY}
        testId="query-error"
      />,
    );

    const banner = screen.getByTestId("query-error");
    expect(banner).toHaveTextContent(COPY.viewForbidden);
    expect(screen.queryByRole("button", { name: /retry/i })).not.toBeInTheDocument();
  });

  it("renders the session-expired copy with a /login link for the unauthenticated kind", () => {
    renderWithIntl(
      <QueryErrorBanner
        kind={{ kind: "unauthenticated" }}
        onRetry={vi.fn()}
        copy={COPY}
        testId="query-error"
      />,
    );

    const banner = screen.getByTestId("query-error");
    expect(banner).toHaveTextContent(COPY.sessionExpired);

    const link = screen.getByRole("link", { name: COPY.signInAgain });
    expect(link).toHaveAttribute("href", "/login");
    expect(screen.queryByRole("button", { name: /retry/i })).not.toBeInTheDocument();
  });

  it.each(["network", "internal", "cancelled", "other", "unauthenticated", "forbidden"] as const)(
    "renders the translated %s banner and a Retry button",
    (error) => {
      renderWithIntl(
        <QueryErrorBanner
          kind={{ kind: "banner", error }}
          onRetry={vi.fn()}
          copy={COPY}
          testId="query-error"
        />,
      );

      const banner = screen.getByTestId("query-error");
      expect(banner).toHaveTextContent(enMessages.Errors[error === "other" ? "unknown" : error]);
      expect(screen.getByRole("button", { name: COPY.retry })).toBeInTheDocument();
    },
  );

  it("renders the not-found copy for a notFound banner kind", () => {
    renderWithIntl(
      <QueryErrorBanner
        kind={{ kind: "banner", error: "notFound" }}
        onRetry={vi.fn()}
        copy={COPY}
        testId="query-error"
      />,
    );

    expect(screen.getByTestId("query-error")).toHaveTextContent(enMessages.Errors.notFound);
    expect(screen.getByRole("button", { name: COPY.retry })).toBeInTheDocument();
  });

  it("invokes onRetry with no arguments when the Retry button is clicked", async () => {
    const user = userEvent.setup();
    const onRetry = vi.fn();
    renderWithIntl(
      <QueryErrorBanner
        kind={{ kind: "banner", error: "other" }}
        onRetry={onRetry}
        copy={COPY}
        testId="query-error"
      />,
    );

    await user.click(screen.getByRole("button", { name: COPY.retry }));

    expect(onRetry).toHaveBeenCalledOnce();
    // Refetch would treat the click event as query variables.
    expect(onRetry).toHaveBeenCalledWith();
  });
});
