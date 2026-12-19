// @vitest-environment happy-dom
import { screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { type ComponentProps, useState } from "react";
import { describe, expect, it, vi } from "vitest";

// Render-count probe: wrap next-intl's `useTranslations` (calling through to the
// real impl, so translations still resolve) and count invocations. A component
// calls `useTranslations` exactly once per render, so this counts renders.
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
import { ValidateResult } from "./validate-result";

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
  // Behavioral proof via a render-count probe: `ValidateResult` calls
  // `useTranslations` exactly once per its own render (see the module mock at
  // the top of this file), so `intlProbe.calls` tracks its render count in this
  // isolated tree. An unrelated parent state change leaves it unchanged (memo
  // bail-out); a changed `result` reference bumps it (real re-render), proving
  // the bail-out is a genuine memo hit rather than a probe that never advances.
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

    // Unrelated parent state change: memoized child bails out, no extra render.
    await user.click(screen.getByTestId("bump"));
    expect(intlProbe.calls).toBe(baseline);

    // A changed `result` reference re-renders the memoized child.
    await user.click(screen.getByTestId("swap"));
    await waitFor(() => expect(intlProbe.calls).toBeGreaterThan(baseline));
  });
});
