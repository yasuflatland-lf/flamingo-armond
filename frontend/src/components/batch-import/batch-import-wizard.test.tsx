// @vitest-environment happy-dom
import { ApolloClient } from "@apollo/client";
import type { MockedResponse } from "@apollo/client/testing";
import { MockedProvider } from "@apollo/client/testing/react";
import { screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { type ComponentProps, useState } from "react";
import { afterEach, describe, expect, it, type Mock, vi } from "vitest";

// Call-through spy on the encoder: every call runs the real implementation until
// a test arms a one-shot throw, which is how the encode-inside-try tests below
// simulate the RangeError an oversized input would raise.
const encoderProbe = vi.hoisted(() => ({
  encode: undefined as unknown as Mock<(text: string) => string>,
}));
vi.mock("@/lib/encode-utf8-base64", async (importOriginal) => {
  const actual = await importOriginal<typeof import("@/lib/encode-utf8-base64")>();
  encoderProbe.encode = vi.fn(actual.encodeUtf8Base64);
  return { ...actual, encodeUtf8Base64: encoderProbe.encode };
});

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

import {
  CardsByCardgroupConnectionDocument,
  ValidateCardImportDocument,
} from "@/generated/graphql";
import { encodeUtf8Base64 } from "@/lib/encode-utf8-base64";
import { renderWithIntl } from "@/test/render-with-intl";
import {
  BatchImportWizard,
  ErrorList,
  type ImportResult,
  resolveStep1Button,
  ValidateResult,
} from "./batch-import-wizard";

// Mirrors PREVIEW_ROW_CAP in batch-import-wizard.tsx. Kept as a local literal so
// the test pins the documented cap rather than importing an internal constant.
const PREVIEW_ROW_CAP = 200;

function makeValidResult(n: number): MockedResponse["result"] {
  return {
    data: {
      validateCardImport: {
        __typename: "CardImportValidationResult" as const,
        valid: true,
        parsedCards: Array.from({ length: n }, (_, i) => ({
          __typename: "ParsedCard" as const,
          front: `f${i + 1}`,
          back: `b${i + 1}`,
          line: i + 1,
        })),
        errors: [],
      },
    },
  };
}

function makeInvalidResult(n: number): MockedResponse["result"] {
  return {
    data: {
      validateCardImport: {
        __typename: "CardImportValidationResult" as const,
        valid: false,
        parsedCards: [],
        errors: Array.from({ length: n }, (_, i) => ({
          __typename: "CardImportError" as const,
          line: i + 1,
          message: `err${i + 1}`,
          kind: "UNRECOGNIZED" as const,
        })),
      },
    },
  };
}

const TARGET_ID = "tgt-1";
const TARGET_NAME = "Spanish Vocab";

const TWO_LINE_TEXT = "apple\tred fruit\nbanana\tyellow fruit";
// Ends in an unpaired low surrogate, which TextEncoder encodes as U+FFFD ("YQli77+9").
const LONE_SURROGATE_TEXT = "a\tb\ude00";

function validateMock(text: string, result: MockedResponse["result"]): MockedResponse {
  return {
    request: {
      query: ValidateCardImportDocument,
      variables: { input: { payload: encodeUtf8Base64(text) } },
    },
    result,
  };
}

const VALID_RESULT: MockedResponse["result"] = {
  data: {
    validateCardImport: {
      __typename: "CardImportValidationResult" as const,
      valid: true,
      parsedCards: [
        { __typename: "ParsedCard" as const, front: "apple", back: "red fruit", line: 1 },
        { __typename: "ParsedCard" as const, front: "banana", back: "yellow fruit", line: 2 },
      ],
      errors: [],
    },
  },
};

const INVALID_RESULT: MockedResponse["result"] = {
  data: {
    validateCardImport: {
      __typename: "CardImportValidationResult" as const,
      valid: false,
      parsedCards: [],
      errors: [
        {
          __typename: "CardImportError" as const,
          line: 1,
          message: "missing tab separator",
          kind: "UNRECOGNIZED" as const,
        },
      ],
    },
  },
};

const OK_IMPORT: ImportResult = {
  __typename: "ImportCardsPayload",
  inserted: 2,
  updated: 0,
  errors: [],
};

function renderWizard(
  opts: {
    mocks?: MockedResponse[];
    onImport?: (payload: string) => Promise<ImportResult | null>;
    importing?: boolean;
  } = {},
) {
  const onImported = vi.fn();
  const onCancel = vi.fn();
  const onImport = opts.onImport ?? vi.fn(async () => OK_IMPORT);
  const utils = renderWithIntl(
    <MockedProvider mocks={opts.mocks ?? []}>
      <BatchImportWizard
        onImport={onImport}
        importing={opts.importing ?? false}
        refetchDocument={CardsByCardgroupConnectionDocument}
        targetId={TARGET_ID}
        targetName={TARGET_NAME}
        onImported={onImported}
        onCancel={onCancel}
      />
    </MockedProvider>,
  );
  return { onImported, onCancel, onImport, ...utils };
}

async function typePayload(user: ReturnType<typeof userEvent.setup>, text: string) {
  const textarea = screen.getByLabelText(/cards to import/i);
  await user.click(textarea);
  await user.paste(text);
  return textarea;
}

async function advanceToStep2(user: ReturnType<typeof userEvent.setup>, text = TWO_LINE_TEXT) {
  await typePayload(user, text);
  await user.click(screen.getByRole("button", { name: /^validate$/i }));
  const importButton = await screen.findByRole("button", { name: /^import$/i });
  await waitFor(() => expect(importButton).toBeEnabled());
  await user.click(importButton);
}

describe("resolveStep1Button", () => {
  it("empty: text blank -> validate, no action, disabled", () => {
    expect(
      resolveStep1Button({ hasText: false, validating: false, result: null, isStale: false }),
    ).toEqual({ labelKey: "validate", action: null, disabled: true });
  });

  it("ready: text present, not yet validated -> validate, validate action, enabled", () => {
    expect(
      resolveStep1Button({ hasText: true, validating: false, result: null, isStale: false }),
    ).toEqual({ labelKey: "validate", action: "validate", disabled: false });
  });

  it("validating: request in flight -> validating, no action, disabled", () => {
    expect(
      resolveStep1Button({ hasText: true, validating: true, result: null, isStale: false }),
    ).toEqual({ labelKey: "validating", action: null, disabled: true });
  });

  it("valid + fresh: -> import, continue action, enabled", () => {
    expect(
      resolveStep1Button({
        hasText: true,
        validating: false,
        result: {
          __typename: "CardImportValidationResult",
          valid: true,
          parsedCards: [],
          errors: [],
        },
        isStale: false,
      }),
    ).toEqual({ labelKey: "import", action: "continue", disabled: false });
  });

  it("valid but stale (edited since validate): -> validate, validate action, enabled", () => {
    expect(
      resolveStep1Button({
        hasText: true,
        validating: false,
        result: {
          __typename: "CardImportValidationResult",
          valid: true,
          parsedCards: [],
          errors: [],
        },
        isStale: true,
      }),
    ).toEqual({ labelKey: "validate", action: "validate", disabled: false });
  });

  it("invalid: -> validate (re-run), validate action, enabled", () => {
    expect(
      resolveStep1Button({
        hasText: true,
        validating: false,
        result: {
          __typename: "CardImportValidationResult",
          valid: false,
          parsedCards: [],
          errors: [{ __typename: "CardImportError", line: 1, message: "x", kind: "HARD" as const }],
        },
        isStale: false,
      }),
    ).toEqual({ labelKey: "validate", action: "validate", disabled: false });
  });
});

describe("<BatchImportWizard>", () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("empty state: the forward button reads Validate and is disabled", () => {
    renderWizard();
    const btn = screen.getByTestId("batch-import-step1-btn");
    expect(btn).toHaveTextContent(/validate/i);
    expect(btn).toBeDisabled();
  });

  it("step 1 progress bar caption reads Paste & review", () => {
    renderWizard();
    expect(screen.getByText(/paste & review/i)).toBeInTheDocument();
  });

  it("accessible name of the textarea contains both the label and the separator rule", () => {
    renderWizard();
    expect(screen.getByLabelText(/cards to import/i)).toHaveAccessibleName(
      /cards to import.*separate each pair with a tab/i,
    );
    // The accessible name comes from a single <label> whose text includes the Tab-separator hint.
    expect(document.querySelectorAll('label[for="batch-import-payload"]')).toHaveLength(1);
  });

  it("valid validate: shows valid status, a collapsed preview, and an Import button", async () => {
    const user = userEvent.setup();
    renderWizard({ mocks: [validateMock(TWO_LINE_TEXT, VALID_RESULT)] });
    await typePayload(user, TWO_LINE_TEXT);
    await user.click(screen.getByRole("button", { name: /^validate$/i }));
    expect(await screen.findByTestId("batch-import-validate-status")).toBeInTheDocument();
    expect(screen.getByRole("status")).toHaveTextContent(/✓ Valid — 2 cards parsed/i);
    expect(await screen.findByRole("button", { name: /^import$/i })).toBeEnabled();
    // Preview is collapsed by default.
    expect(screen.queryByText("apple")).toBeNull();
    // Expanding the collapsible reveals the preview rows.
    await user.click(screen.getByRole("button", { name: /show preview \(2\)/i }));
    await waitFor(() => {
      expect(screen.getByText("apple")).toBeInTheDocument();
    });
  });

  it("editing the textarea after a valid validate reverts the button to Validate", async () => {
    const user = userEvent.setup();
    renderWizard({ mocks: [validateMock(TWO_LINE_TEXT, VALID_RESULT)] });
    await typePayload(user, TWO_LINE_TEXT);
    await user.click(screen.getByRole("button", { name: /^validate$/i }));
    await waitFor(() => {
      expect(screen.getByRole("button", { name: /^import$/i })).toBeEnabled();
    });
    // Append text — validatedPayload now differs from payloadText.
    await user.click(screen.getByLabelText(/cards to import/i));
    await user.paste("\ncherry\tcherry");
    await waitFor(() => {
      expect(screen.queryByRole("button", { name: /^import$/i })).not.toBeInTheDocument();
    });
    expect(screen.getByRole("button", { name: /^validate$/i })).toBeEnabled();
  });

  it("invalid validate: shows invalid status and an open error list; button stays Validate", async () => {
    const user = userEvent.setup();
    renderWizard({ mocks: [validateMock(TWO_LINE_TEXT, INVALID_RESULT)] });
    await typePayload(user, TWO_LINE_TEXT);
    await user.click(screen.getByRole("button", { name: /^validate$/i }));
    expect(await screen.findByText(/missing tab separator/i)).toBeInTheDocument();
    expect(screen.getByRole("status")).toHaveTextContent(/✕ Invalid — 1 error/i);
    expect(screen.getByTestId("batch-import-step1-btn")).toHaveTextContent(/validate/i);
  });

  it("Import advances to step 2 with a confirm heading naming the target", async () => {
    const user = userEvent.setup();
    renderWizard({ mocks: [validateMock(TWO_LINE_TEXT, VALID_RESULT)] });
    await typePayload(user, TWO_LINE_TEXT);
    await user.click(screen.getByRole("button", { name: /^validate$/i }));
    const importButton = await screen.findByRole("button", { name: /^import$/i });
    await waitFor(() => expect(importButton).toBeEnabled());
    await user.click(importButton);
    expect(await screen.findByRole("heading")).toHaveTextContent(TARGET_NAME);
  });

  it("step 2 back button is disabled while importing is true", async () => {
    const user = userEvent.setup();
    renderWizard({ mocks: [validateMock(TWO_LINE_TEXT, VALID_RESULT)], importing: true });
    await typePayload(user, TWO_LINE_TEXT);
    await user.click(screen.getByRole("button", { name: /^validate$/i }));
    const importButton = await screen.findByRole("button", { name: /^import$/i });
    await waitFor(() => expect(importButton).toBeEnabled());
    await user.click(importButton);
    expect(screen.getByRole("button", { name: /paste & review/i })).toBeDisabled();
  });

  it("successful import calls onImport, refetches the connection, and calls onImported", async () => {
    const user = userEvent.setup();
    const refetchSpy = vi
      .spyOn(ApolloClient.prototype, "refetchQueries")
      // biome-ignore lint/suspicious/noExplicitAny: test stub for refetchQueries return
      .mockResolvedValue({} as any);
    const onImport = vi.fn(async () => OK_IMPORT);
    const { onImported } = renderWizard({
      mocks: [validateMock(TWO_LINE_TEXT, VALID_RESULT)],
      onImport,
    });
    await advanceToStep2(user);
    const confirm = await screen.findByTestId("batch-import-confirm-btn");
    await user.click(confirm);
    await waitFor(() => expect(onImport).toHaveBeenCalledWith(encodeUtf8Base64(TWO_LINE_TEXT)));
    expect(refetchSpy).toHaveBeenCalledWith({ include: [CardsByCardgroupConnectionDocument] });
    await waitFor(() => expect(onImported).toHaveBeenCalledTimes(1));
  });

  it("validate with a lone surrogate sends a U+FFFD payload instead of failing silently", async () => {
    const user = userEvent.setup();
    renderWizard({ mocks: [validateMock(LONE_SURROGATE_TEXT, VALID_RESULT)] });
    await typePayload(user, LONE_SURROGATE_TEXT);
    await user.click(screen.getByRole("button", { name: /^validate$/i }));
    const importButton = await screen.findByRole("button", { name: /^import$/i });
    await waitFor(() => expect(importButton).toBeEnabled());
  });

  it("import with a lone surrogate calls onImport with the U+FFFD payload", async () => {
    const user = userEvent.setup();
    vi.spyOn(ApolloClient.prototype, "refetchQueries")
      // biome-ignore lint/suspicious/noExplicitAny: test stub for refetchQueries return
      .mockResolvedValue({} as any);
    const onImport = vi.fn(async () => OK_IMPORT);
    renderWizard({ mocks: [validateMock(LONE_SURROGATE_TEXT, VALID_RESULT)], onImport });
    await advanceToStep2(user, LONE_SURROGATE_TEXT);
    await user.click(await screen.findByTestId("batch-import-confirm-btn"));
    await waitFor(() => expect(onImport).toHaveBeenCalledWith("YQli77+9"));
  });

  describe("when the payload encoder throws", () => {
    afterEach(() => {
      // Restores the real encoder and drops a one-shot throw a test never consumed.
      encoderProbe.encode.mockReset();
    });

    function armEncoderFailure() {
      encoderProbe.encode.mockImplementationOnce(() => {
        throw new RangeError("Invalid string length");
      });
    }

    it("validate shows the error banner instead of rejecting the click handler", async () => {
      const user = userEvent.setup();
      renderWizard();
      await typePayload(user, TWO_LINE_TEXT);
      armEncoderFailure();
      await user.click(screen.getByRole("button", { name: /^validate$/i }));
      expect(await screen.findByRole("alert")).toBeInTheDocument();
      expect(screen.queryByRole("button", { name: /^import$/i })).not.toBeInTheDocument();
    });

    it("import shows the error banner, skips onImport and stays on step 2 for retry", async () => {
      const user = userEvent.setup();
      const { onImport, onImported } = renderWizard({
        mocks: [validateMock(TWO_LINE_TEXT, VALID_RESULT)],
      });
      await advanceToStep2(user);
      const confirm = await screen.findByTestId("batch-import-confirm-btn");
      armEncoderFailure();
      await user.click(confirm);
      expect(await screen.findByRole("alert")).toBeInTheDocument();
      expect(onImport).not.toHaveBeenCalled();
      expect(onImported).not.toHaveBeenCalled();
      expect(screen.getByTestId("batch-import-confirm-btn")).toBeEnabled();
    });
  });

  it("import with error rows stays on step 2 and does not call onImported", async () => {
    const user = userEvent.setup();
    vi.spyOn(ApolloClient.prototype, "refetchQueries")
      // biome-ignore lint/suspicious/noExplicitAny: test stub for refetchQueries return
      .mockResolvedValue({} as any);
    const onImport = vi.fn(
      async (): Promise<ImportResult> => ({
        __typename: "ImportCardsPayload" as const,
        inserted: 1,
        updated: 0,
        errors: [
          {
            __typename: "CardImportError" as const,
            line: 2,
            message: "boom",
            kind: "HARD" as const,
          },
        ],
      }),
    );
    const { onImported } = renderWizard({
      mocks: [validateMock(TWO_LINE_TEXT, VALID_RESULT)],
      onImport,
    });
    await advanceToStep2(user);
    await user.click(await screen.findByTestId("batch-import-confirm-btn"));
    expect(await screen.findByText(/boom/i)).toBeInTheDocument();
    expect(onImported).not.toHaveBeenCalled();
  });

  it("import with a duplicate (warning) row shows amber styling and a warning summary; Done closes", async () => {
    const user = userEvent.setup();
    vi.spyOn(ApolloClient.prototype, "refetchQueries")
      // biome-ignore lint/suspicious/noExplicitAny: test stub for refetchQueries return
      .mockResolvedValue([] as any);
    const onImport = vi.fn(
      async (): Promise<ImportResult> => ({
        __typename: "ImportCardsPayload" as const,
        inserted: 1,
        updated: 0,
        errors: [
          {
            __typename: "CardImportError" as const,
            line: 2,
            message: "duplicate front",
            kind: "DUPLICATE" as const,
          },
        ],
      }),
    );
    const { onImported } = renderWizard({
      mocks: [validateMock(TWO_LINE_TEXT, VALID_RESULT)],
      onImport,
    });
    await advanceToStep2(user);
    await user.click(await screen.findByTestId("batch-import-confirm-btn"));
    await waitFor(() => expect(screen.getByText(/duplicate front/i)).toBeInTheDocument());
    // Duplicate rows are counted and labelled as warnings, not errors (warning band, not red).
    const warningRow = screen.getByText(/duplicate front/i).closest("li");
    expect(warningRow).toHaveClass("bg-warning/15");
    expect(warningRow).not.toHaveClass("bg-destructive/10");
    // The result summary counts the duplicate as a warning, not an error.
    const statuses = screen.getAllByRole("status");
    expect(
      statuses.some((el) => /1 inserted, 0 updated, 1 warning/i.test(el.textContent ?? "")),
    ).toBe(true);
    // onImported NOT called on a partial result; Done closes the sheet.
    expect(onImported).not.toHaveBeenCalled();
    await user.click(screen.getByRole("button", { name: /^done$/i }));
    expect(onImported).toHaveBeenCalledTimes(1);
  });

  it("clicking the completed progress-bar segment also returns to step 1", async () => {
    const user = userEvent.setup();
    renderWizard({ mocks: [validateMock(TWO_LINE_TEXT, VALID_RESULT)] });
    await advanceToStep2(user);
    await user.click(screen.getByRole("button", { name: /paste & review/i }));
    // Back on step 1: textarea content preserved.
    expect(screen.getByTestId("batch-import-payload")).toHaveValue(TWO_LINE_TEXT);
  });

  it("validate transport/network error shows a banner and leaves the forward action disabled", async () => {
    const user = userEvent.setup();
    renderWizard({
      mocks: [
        {
          request: {
            query: ValidateCardImportDocument,
            variables: { input: { payload: encodeUtf8Base64(TWO_LINE_TEXT) } },
          },
          error: new Error("network error"),
        },
      ],
    });
    await typePayload(user, TWO_LINE_TEXT);
    await user.click(screen.getByRole("button", { name: /^validate$/i }));
    await waitFor(() => {
      expect(screen.getByRole("alert")).toBeInTheDocument();
    });
    // No preview rows rendered after a network error.
    expect(screen.queryByText("apple")).not.toBeInTheDocument();
    // Forward action is not in the import-enabled state.
    expect(screen.queryByRole("button", { name: /^import$/i })).not.toBeInTheDocument();
  });

  it("all-failed import shows the destructive banner; Done still closes", async () => {
    const user = userEvent.setup();
    vi.spyOn(ApolloClient.prototype, "refetchQueries")
      // biome-ignore lint/suspicious/noExplicitAny: test stub for refetchQueries return
      .mockResolvedValue({} as any);
    const onImport = vi.fn(
      async (): Promise<ImportResult> => ({
        __typename: "ImportCardsPayload" as const,
        inserted: 0,
        updated: 0,
        errors: [
          {
            __typename: "CardImportError" as const,
            line: 1,
            message: "nope",
            kind: "HARD" as const,
          },
        ],
      }),
    );
    const { onImported } = renderWizard({
      mocks: [validateMock(TWO_LINE_TEXT, VALID_RESULT)],
      onImport,
    });
    await advanceToStep2(user);
    await user.click(await screen.findByTestId("batch-import-confirm-btn"));
    await waitFor(() =>
      expect(screen.getByText(/import failed: no cards persisted/i)).toBeInTheDocument(),
    );
    expect(onImported).not.toHaveBeenCalled();
    await user.click(await screen.findByRole("button", { name: /done/i }));
    expect(onImported).toHaveBeenCalledTimes(1);
  });

  it("import rejection shows a banner and stays on step 2 for retry", async () => {
    const user = userEvent.setup();
    const onImport = vi.fn(async () => {
      throw new Error("network down");
    });
    const { onImported } = renderWizard({
      mocks: [validateMock(TWO_LINE_TEXT, VALID_RESULT)],
      onImport,
    });
    await advanceToStep2(user);
    await user.click(await screen.findByTestId("batch-import-confirm-btn"));
    // handleImport's outer catch sets bannerError -> role=alert banner.
    await waitFor(() => {
      expect(screen.getByRole("alert")).toBeInTheDocument();
    });
    expect(await screen.findByTestId("batch-import-confirm-btn")).toBeInTheDocument();
    expect(onImported).not.toHaveBeenCalled();
  });

  it("post-import '← Back to edit' returns to step 1 and re-requires a validate", async () => {
    const user = userEvent.setup();
    vi.spyOn(ApolloClient.prototype, "refetchQueries")
      // biome-ignore lint/suspicious/noExplicitAny: test stub for refetchQueries return
      .mockResolvedValue([] as any);
    // Partial failure keeps the sheet open on the result panel.
    const onImport = vi.fn(
      async (): Promise<ImportResult> => ({
        __typename: "ImportCardsPayload" as const,
        inserted: 1,
        updated: 0,
        errors: [
          {
            __typename: "CardImportError" as const,
            line: 2,
            message: "duplicate front",
            kind: "DUPLICATE" as const,
          },
        ],
      }),
    );
    renderWizard({ mocks: [validateMock(TWO_LINE_TEXT, VALID_RESULT)], onImport });
    await advanceToStep2(user);
    await user.click(await screen.findByTestId("batch-import-confirm-btn"));
    // Result banner visible.
    await waitFor(() => {
      expect(screen.getByText(/duplicate front/i)).toBeInTheDocument();
    });
    // Back to edit from the result panel returns to step 1.
    await user.click(screen.getByRole("button", { name: /back to edit/i }));
    // setValidatedPayload(null) ran on success, so the forward button reverts to Validate.
    const validateButton = screen.getByRole("button", { name: /^validate$/i });
    expect(validateButton).toBeEnabled();
    expect(screen.queryByRole("button", { name: /^import$/i })).not.toBeInTheDocument();
  });

  it("the back link returns to step 1 preserving the textarea content", async () => {
    const user = userEvent.setup();
    renderWizard({ mocks: [validateMock(TWO_LINE_TEXT, VALID_RESULT)] });
    await advanceToStep2(user);
    await user.click(await screen.findByRole("button", { name: /back to edit/i }));
    expect(screen.getByTestId("batch-import-payload")).toHaveValue(TWO_LINE_TEXT);
  });

  it("step 1: clicking Back to Cardgroup invokes onCancel", async () => {
    const user = userEvent.setup();
    const { onCancel } = renderWizard();
    await user.click(screen.getByRole("button", { name: /back to cardgroup/i }));
    expect(onCancel).toHaveBeenCalledTimes(1);
  });
});

describe("BatchImportWizard footer layout", () => {
  // Pins the WizardFooter left→right slot order across all three footers:
  // Cancel→primary (step 1), Back→Import (step 2 confirm), Back→Done (step 2 result).
  function assertBefore(left: HTMLElement, right: HTMLElement) {
    expect(left.compareDocumentPosition(right) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
  }

  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("step 1: Back to Cardgroup sits before the primary action", () => {
    renderWizard();
    assertBefore(
      screen.getByRole("button", { name: /back to cardgroup/i }),
      screen.getByTestId("batch-import-step1-btn"),
    );
  });

  it("step 2 (confirm): Back to edit sits before the Import action", async () => {
    const user = userEvent.setup();
    renderWizard({ mocks: [validateMock(TWO_LINE_TEXT, VALID_RESULT)] });
    await advanceToStep2(user);
    assertBefore(
      await screen.findByRole("button", { name: /back to edit/i }),
      screen.getByTestId("batch-import-confirm-btn"),
    );
  });

  it("step 2 (result): Back to edit sits before Done", async () => {
    const user = userEvent.setup();
    vi.spyOn(ApolloClient.prototype, "refetchQueries")
      // biome-ignore lint/suspicious/noExplicitAny: test stub for refetchQueries return
      .mockResolvedValue({} as any);
    // Leave a non-empty error row so the result view stays open (no onImported close).
    const onImport = vi.fn(
      async (): Promise<ImportResult> => ({
        __typename: "ImportCardsPayload" as const,
        inserted: 1,
        updated: 0,
        errors: [
          {
            __typename: "CardImportError" as const,
            line: 2,
            message: "boom",
            kind: "HARD" as const,
          },
        ],
      }),
    );
    renderWizard({ mocks: [validateMock(TWO_LINE_TEXT, VALID_RESULT)], onImport });
    await advanceToStep2(user);
    await user.click(await screen.findByTestId("batch-import-confirm-btn"));
    assertBefore(
      await screen.findByRole("button", { name: /back to edit/i }),
      screen.getByRole("button", { name: /done/i }),
    );
  });
});

describe("BatchImportWizard preview cap", () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("caps the preview table at PREVIEW_ROW_CAP rows and summarises the rest", async () => {
    const user = userEvent.setup();
    renderWizard({ mocks: [validateMock(TWO_LINE_TEXT, makeValidResult(250))] });
    await typePayload(user, TWO_LINE_TEXT);
    await user.click(screen.getByRole("button", { name: /^validate$/i }));
    // The collapsed toggle still reports the FULL parsed count.
    await user.click(await screen.findByRole("button", { name: /show preview \(250\)/i }));
    await waitFor(() => expect(screen.getByText("f1")).toBeInTheDocument());
    // The capped row renders; rows past the cap do not.
    expect(screen.getByText(`f${PREVIEW_ROW_CAP}`)).toBeInTheDocument();
    expect(screen.queryByText(`f${PREVIEW_ROW_CAP + 1}`)).toBeNull();
    expect(screen.queryByText("f250")).toBeNull();
    // A single overflow line summarises the hidden rows.
    expect(screen.getByText(/50 more rows/i)).toBeInTheDocument();
  });

  it("caps the error list at PREVIEW_ROW_CAP rows and summarises the rest", async () => {
    const user = userEvent.setup();
    renderWizard({ mocks: [validateMock(TWO_LINE_TEXT, makeInvalidResult(250))] });
    await typePayload(user, TWO_LINE_TEXT);
    await user.click(screen.getByRole("button", { name: /^validate$/i }));
    // Invalid result auto-opens the error list; it renders the cap plus one summary li.
    await waitFor(() => expect(screen.getAllByRole("listitem")).toHaveLength(PREVIEW_ROW_CAP + 1));
    expect(screen.getByText(/50 more rows/i)).toBeInTheDocument();
  });
});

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
  // Structural guard: the result tables are React.memo components, so a stable
  // `result` / `errors` prop bails out of the wizard's per-keystroke re-renders.
  it("wraps ValidateResult and ErrorList in React.memo", () => {
    const memoTag = Symbol.for("react.memo");
    expect((ValidateResult as unknown as { $$typeof: symbol }).$$typeof).toBe(memoTag);
    expect((ErrorList as unknown as { $$typeof: symbol }).$$typeof).toBe(memoTag);
  });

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
