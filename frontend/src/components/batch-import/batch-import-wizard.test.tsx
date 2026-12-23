// @vitest-environment happy-dom
import { ApolloClient } from "@apollo/client";
import type { MockedResponse } from "@apollo/client/testing";
import { MockedProvider } from "@apollo/client/testing/react";
import { screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, type Mock, vi } from "vitest";

// Simulate the RangeError an oversized input would raise.
const encoderProbe = vi.hoisted(() => ({
  encode: undefined as unknown as Mock<(text: string) => string>,
}));
vi.mock("@/lib/encode-utf8-base64", async (importOriginal) => {
  const actual = await importOriginal<typeof import("@/lib/encode-utf8-base64")>();
  encoderProbe.encode = vi.fn(actual.encodeUtf8Base64);
  return { ...actual, encodeUtf8Base64: encoderProbe.encode };
});

import {
  type CardImportTarget,
  CardsByCardgroupConnectionDocument,
  ValidateCardImportDocument,
} from "@/generated/graphql";
import { encodeUtf8Base64 } from "@/lib/encode-utf8-base64";
import { renderWithIntl } from "@/test/render-with-intl";
import { BatchImportWizard, type ImportResult } from "./batch-import-wizard";

// Use a local literal to pin the preview cap independently of the implementation.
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
// TextEncoder replaces the unpaired low surrogate with U+FFFD.
const LONE_SURROGATE_TEXT = "a\tb\ude00";

function validateMock(
  text: string,
  result: MockedResponse["result"],
  target: CardImportTarget = "CARDGROUP",
): MockedResponse {
  return {
    request: {
      query: ValidateCardImportDocument,
      variables: { input: { payload: encodeUtf8Base64(text), target } },
    },
    result,
  };
}

const VALID_RESULT = {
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
} satisfies MockedResponse["result"];

const TEXT_WITH_SKIPPED_ROW = `${TWO_LINE_TEXT}\ncherry`;
const VALID_WITH_SKIPPED_RESULT: MockedResponse["result"] = {
  data: {
    validateCardImport: {
      ...VALID_RESULT.data.validateCardImport,
      errors: [
        {
          __typename: "CardImportError",
          line: 3,
          message: "missing back",
          kind: "FRONT_ONLY",
        },
      ],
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
    target?: CardImportTarget;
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
        target={opts.target ?? "CARDGROUP"}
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
    expect(screen.queryByText("apple")).toBeNull();
    await user.click(screen.getByRole("button", { name: /show preview \(2\)/i }));
    await waitFor(() => {
      expect(screen.getByText("apple")).toBeInTheDocument();
    });
  });

  it("valid with skipped rows: shows the skipped status, an open skipped-row list and an Import button", async () => {
    const user = userEvent.setup();
    renderWizard({ mocks: [validateMock(TEXT_WITH_SKIPPED_ROW, VALID_WITH_SKIPPED_RESULT)] });
    await typePayload(user, TEXT_WITH_SKIPPED_ROW);
    await user.click(screen.getByRole("button", { name: /^validate$/i }));

    const status = await screen.findByTestId("batch-import-validate-status");
    expect(status).toHaveTextContent("2 cards ready — 1 row will be skipped");
    expect(status).toHaveClass("bg-warning/15", "text-warning-foreground");
    const toggle = screen.getByTestId("batch-import-errors-toggle");
    expect(toggle).toHaveTextContent("Hide skipped rows");
    expect(toggle).toHaveAttribute("aria-expanded", "true");
    expect(screen.getByText(/missing back/i).closest("ul")).toHaveAttribute("role", "status");
    expect(screen.getByRole("button", { name: /^import$/i })).toBeEnabled();
  });

  it("valid with skipped rows: the confirm step states how many rows will be skipped", async () => {
    const user = userEvent.setup();
    renderWizard({ mocks: [validateMock(TEXT_WITH_SKIPPED_ROW, VALID_WITH_SKIPPED_RESULT)] });
    await advanceToStep2(user, TEXT_WITH_SKIPPED_ROW);
    expect(screen.getByTestId("batch-import-confirm-skipped")).toHaveTextContent(
      "1 row will be skipped.",
    );
    expect(screen.getByRole("heading")).toHaveTextContent("Import 2 cards into Spanish Vocab?");
    expect(screen.getByTestId("batch-import-confirm-btn")).toHaveTextContent("Import 2 cards");
  });

  it("validate sends the target given by the caller", async () => {
    const user = userEvent.setup();
    renderWizard({
      target: "MASTER_CARDGROUP",
      mocks: [validateMock(TWO_LINE_TEXT, VALID_RESULT, "MASTER_CARDGROUP")],
    });
    await typePayload(user, TWO_LINE_TEXT);
    await user.click(screen.getByRole("button", { name: /^validate$/i }));
    expect(await screen.findByRole("button", { name: /^import$/i })).toBeEnabled();
  });

  it("editing the textarea after a valid validate reverts the button to Validate", async () => {
    const user = userEvent.setup();
    renderWizard({ mocks: [validateMock(TWO_LINE_TEXT, VALID_RESULT)] });
    await typePayload(user, TWO_LINE_TEXT);
    await user.click(screen.getByRole("button", { name: /^validate$/i }));
    await waitFor(() => {
      expect(screen.getByRole("button", { name: /^import$/i })).toBeEnabled();
    });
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
    expect(screen.getByRole("alert")).toHaveTextContent("missing tab separator");
    const toggle = screen.getByTestId("batch-import-errors-toggle");
    expect(toggle).toHaveAttribute("aria-expanded", "true");
    expect(toggle).toHaveTextContent("Hide errors");
    await user.click(toggle);
    expect(toggle).toHaveTextContent("Show errors (1)");
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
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
            kind: "FRONT_ONLY" as const,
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
    expect(screen.getByRole("button", { name: /^done$/i })).toBeInTheDocument();
    expect(screen.queryByTestId("batch-import-confirm-btn")).not.toBeInTheDocument();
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
    const warningRow = screen.getByText(/duplicate front/i).closest("li");
    expect(warningRow).toHaveClass("bg-warning/15");
    expect(warningRow).not.toHaveClass("bg-destructive/10");
    const statuses = screen.getAllByRole("status");
    expect(
      statuses.some((el) => /1 inserted, 0 updated, 1 warning/i.test(el.textContent ?? "")),
    ).toBe(true);
    expect(onImported).not.toHaveBeenCalled();
    await user.click(screen.getByRole("button", { name: /^done$/i }));
    expect(onImported).toHaveBeenCalledTimes(1);
  });

  it("import with skipped rows of every non-HARD kind uses warning styling", async () => {
    const user = userEvent.setup();
    vi.spyOn(ApolloClient.prototype, "refetchQueries")
      // biome-ignore lint/suspicious/noExplicitAny: test stub for refetchQueries return
      .mockResolvedValue({} as any);
    const kinds = ["FRONT_ONLY", "BACK_ONLY", "UNRECOGNIZED", "INVALID_ROW", "DUPLICATE"] as const;
    const onImport = vi.fn(
      async (): Promise<ImportResult> => ({
        __typename: "ImportCardsPayload",
        inserted: 0,
        updated: 2,
        errors: kinds.map((kind, i) => ({
          __typename: "CardImportError",
          line: i + 3,
          message: `Skipped row ${i + 3}`,
          kind,
        })),
      }),
    );
    const { onImported } = renderWizard({
      mocks: [validateMock(TWO_LINE_TEXT, VALID_RESULT)],
      onImport,
    });
    await advanceToStep2(user);
    await user.click(await screen.findByTestId("batch-import-confirm-btn"));
    expect(await screen.findByRole("status")).toHaveTextContent(
      "0 inserted, 2 updated, 5 warnings",
    );
    const rows = screen.getAllByRole("listitem");
    expect(rows).toHaveLength(kinds.length);
    for (const row of rows) {
      expect(row).toHaveClass("bg-warning/15", "text-warning-foreground");
      expect(row).not.toHaveClass("bg-destructive/10");
    }
    expect(onImported).not.toHaveBeenCalled();
  });

  it("clicking the completed progress-bar segment also returns to step 1", async () => {
    const user = userEvent.setup();
    renderWizard({ mocks: [validateMock(TWO_LINE_TEXT, VALID_RESULT)] });
    await advanceToStep2(user);
    await user.click(screen.getByRole("button", { name: /paste & review/i }));
    expect(screen.getByTestId("batch-import-payload")).toHaveValue(TWO_LINE_TEXT);
  });

  it("validate transport/network error shows a banner and leaves the forward action disabled", async () => {
    const user = userEvent.setup();
    renderWizard({
      mocks: [
        {
          request: {
            query: ValidateCardImportDocument,
            variables: { input: { payload: encodeUtf8Base64(TWO_LINE_TEXT), target: "CARDGROUP" } },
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
    expect(screen.queryByText("apple")).not.toBeInTheDocument();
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
            kind: "FRONT_ONLY" as const,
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
      expect(screen.getByRole("alert")).toHaveTextContent(
        "Import failed: no cards persisted, 1 error.",
      ),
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
    await waitFor(() => {
      expect(screen.getByText(/duplicate front/i)).toBeInTheDocument();
    });
    await user.click(screen.getByRole("button", { name: /back to edit/i }));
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
            kind: "FRONT_ONLY" as const,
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
    await user.click(await screen.findByRole("button", { name: /show preview \(250\)/i }));
    await waitFor(() => expect(screen.getByText("f1")).toBeInTheDocument());
    expect(screen.getByText(`f${PREVIEW_ROW_CAP}`)).toBeInTheDocument();
    expect(screen.queryByText(`f${PREVIEW_ROW_CAP + 1}`)).toBeNull();
    expect(screen.queryByText("f250")).toBeNull();
    expect(screen.getByText(/50 more rows/i)).toBeInTheDocument();
  });

  it("caps the error list at PREVIEW_ROW_CAP rows and summarises the rest", async () => {
    const user = userEvent.setup();
    renderWizard({ mocks: [validateMock(TWO_LINE_TEXT, makeInvalidResult(250))] });
    await typePayload(user, TWO_LINE_TEXT);
    await user.click(screen.getByRole("button", { name: /^validate$/i }));
    await waitFor(() => expect(screen.getAllByRole("listitem")).toHaveLength(PREVIEW_ROW_CAP + 1));
    expect(screen.getByText(/50 more rows/i)).toBeInTheDocument();
  });
});
