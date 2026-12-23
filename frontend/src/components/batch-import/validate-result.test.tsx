// @vitest-environment happy-dom
import { screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { type ComponentProps, useState } from "react";
import { describe, expect, it, vi } from "vitest";

// The render-count probe relies on one useTranslations call per ValidateResult render.
const intlProbe = vi.hoisted(() => ({ calls: 0 }));
vi.mock("next-intl", async (importOriginal) => {
  const actual = await importOriginal<typeof import("next-intl")>();
  return {
    ...actual,
    useTranslations: (...args: Parameters<typeof actual.useTranslations>) => {
      intlProbe.calls += 1;
      return actual.useTranslations(...args);
    },
  };
});

import { renderWithIntl } from "@/test/render-with-intl";
import { isWarningKind, ValidateResult } from "./validate-result";

function Harness({
  resultA,
  resultB,
}: {
  resultA: ComponentProps<typeof ValidateResult>["result"];
  resultB: ComponentProps<typeof ValidateResult>["result"];
}) {
  const [tick, setTick] = useState(0);
  const [useB, setUseB] = useState(false);
  return (
    <>
      <button type="button" data-testid="bump" onClick={() => setTick((t) => t + 1)}>
        {tick}
      </button>
      <button type="button" data-testid="swap" onClick={() => setUseB(true)}>
        swap
      </button>
      <ValidateResult result={useB ? resultB : resultA} />
    </>
  );
}

describe("BatchImportWizard result-table memoization", () => {
  it("does not re-render the preview when unrelated parent state changes", async () => {
    const user = userEvent.setup();
    const resultA = {
      __typename: "CardImportValidationResult" as const,
      valid: true,
      parsedCards: [
        { __typename: "ParsedCard" as const, front: "apple", back: "red fruit", line: 1 },
      ],
      errors: [],
    };
    const resultB = {
      __typename: "CardImportValidationResult" as const,
      valid: true,
      parsedCards: [
        { __typename: "ParsedCard" as const, front: "banana", back: "yellow fruit", line: 1 },
      ],
      errors: [],
    };

    intlProbe.calls = 0;
    renderWithIntl(<Harness resultA={resultA} resultB={resultB} />);
    const baseline = intlProbe.calls;
    expect(baseline).toBeGreaterThan(0);

    await user.click(screen.getByTestId("bump"));
    expect(intlProbe.calls).toBe(baseline);

    await user.click(screen.getByTestId("swap"));
    await waitFor(() => expect(intlProbe.calls).toBeGreaterThan(baseline));
  });
});

describe("ValidateResult skipped rows", () => {
  it("renders the skipped-row list above the preview when the result is valid with warnings", async () => {
    const user = userEvent.setup();
    renderWithIntl(
      <ValidateResult
        result={{
          __typename: "CardImportValidationResult",
          valid: true,
          parsedCards: [{ __typename: "ParsedCard", front: "apple", back: "red fruit", line: 1 }],
          errors: [
            { __typename: "CardImportError", line: 2, message: "missing back", kind: "FRONT_ONLY" },
          ],
        }}
      />,
    );
    const errorsToggle = screen.getByTestId("batch-import-errors-toggle");
    const previewToggle = screen.getByTestId("batch-import-preview-toggle");
    expect(
      errorsToggle.compareDocumentPosition(previewToggle) & Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
    expect(errorsToggle).toHaveAttribute("aria-expanded", "true");
    expect(previewToggle).toHaveAttribute("aria-expanded", "false");
    expect(screen.getByRole("status")).toHaveTextContent("missing back");
    expect(screen.queryByRole("table")).not.toBeInTheDocument();

    await user.click(previewToggle);
    expect(screen.getByRole("table")).toHaveTextContent("apple");
    expect(screen.getByRole("status")).toHaveTextContent("missing back");
    await user.click(errorsToggle);
    expect(errorsToggle).toHaveTextContent("Show skipped rows (1)");
    expect(screen.queryByRole("status")).not.toBeInTheDocument();
    expect(screen.getByRole("table")).toBeInTheDocument();
    await user.click(errorsToggle);
    expect(errorsToggle).toHaveTextContent("Hide skipped rows");
    expect(screen.getByRole("status")).toHaveTextContent("missing back");
  });

  it("isWarningKind is false only for HARD and undefined", () => {
    expect(isWarningKind("HARD")).toBe(false);
    expect(isWarningKind(undefined)).toBe(false);
    for (const kind of [
      "FRONT_ONLY",
      "BACK_ONLY",
      "UNRECOGNIZED",
      "INVALID_ROW",
      "DUPLICATE",
    ] as const) {
      expect(isWarningKind(kind)).toBe(true);
    }
  });
});
