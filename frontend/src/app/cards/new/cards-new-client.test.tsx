// @vitest-environment happy-dom

import { InMemoryCache } from "@apollo/client";
import type { MockedResponse } from "@apollo/client/testing";
import { MockedProvider } from "@apollo/client/testing/react";
import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { GraphQLError } from "graphql";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import {
  CreateCardDocument,
  LastViewedCardgroupFieldsFragmentDoc,
  SetLastViewedCardgroupDocument,
  UpdateCardDocument,
} from "@/generated/graphql";
import { renderWithIntl } from "@/test/render-with-intl";
import { installApolloMockLeakSpy } from "../../../../__tests__/utils/mock-apollo-paginated";
import enMessages from "../../../../messages/en.json";
import CardsNewClient from "./cards-new-client";

type PickerSheetProps = React.ComponentProps<
  typeof import("@/components/cardgroups/cardgroup-picker-sheet").default
>;
let capturedPickerProps: PickerSheetProps | null = null;

vi.mock("@/components/cardgroups/cardgroup-picker-sheet", () => ({
  default: (
    props: React.ComponentProps<
      typeof import("@/components/cardgroups/cardgroup-picker-sheet").default
    >,
  ) => {
    capturedPickerProps = props;
    return null;
  },
}));

const mockPush = vi.fn();
const mockReplace = vi.fn();
let mockSearchParamsValue = "";

vi.mock("next/navigation", () => ({
  useRouter: () => ({ push: mockPush, replace: mockReplace }),
  useSearchParams: () => new URLSearchParams(mockSearchParamsValue),
}));

vi.mock("next/link", () => ({
  default: ({ href, children, ...rest }: { href: string; children: React.ReactNode }) => (
    <a href={href} {...rest}>
      {children}
    </a>
  ),
}));

const CG_ID = "cg-1";
const CG_NAME = "Spanish 101";

const myCardgroups = [
  { id: CG_ID, name: CG_NAME },
  { id: "cg-2", name: "French 101" },
];

function makeCreateMock(args: {
  front: string;
  back: string;
  cardgroupId?: string;
  cardId?: string;
  onCalled?: () => void;
  duplicate?: { existingCardId: string; existingBack: string };
  errors?: GraphQLError[];
  unexpectedPayload?: { __typename: string } | null;
  networkError?: Error;
}): MockedResponse {
  const {
    front,
    back,
    cardgroupId = CG_ID,
    cardId = "card-new-1",
    onCalled,
    duplicate,
    errors,
    networkError,
  } = args;
  if (networkError) {
    return {
      request: {
        query: CreateCardDocument,
        variables: { input: { cardgroupId, front, back } },
      },
      error: networkError,
    };
  }
  return {
    request: {
      query: CreateCardDocument,
      variables: { input: { cardgroupId, front, back } },
    },
    result: () => {
      onCalled?.();
      if (errors) {
        return { errors };
      }
      if (args.unexpectedPayload !== undefined) {
        return { data: { createCard: args.unexpectedPayload } };
      }
      if (duplicate) {
        return {
          data: {
            createCard: {
              __typename: "CardDuplicateFrontError" as const,
              message: "A card with this front already exists in this cardgroup",
              existingCardId: duplicate.existingCardId,
              existingBack: duplicate.existingBack,
            },
          },
        };
      }
      return {
        data: {
          createCard: {
            __typename: "CreateCardSuccess" as const,
            card: {
              __typename: "Card" as const,
              id: cardId,
              front,
              back,
              userCardState: {
                __typename: "UserCardState" as const,
                due: "2026-04-30T00:00:00Z",
                state: 0,
              },
              cardgroupId,
            },
          },
        },
      };
    },
  };
}

function makeUpdateMock(args: {
  id: string;
  back: string;
  cardgroupId?: string;
  front?: string;
  onCalled?: () => void;
  errors?: GraphQLError[];
  networkError?: Error;
}): MockedResponse {
  const { id, back, cardgroupId = CG_ID, front = "apple", onCalled, errors, networkError } = args;
  if (networkError) {
    return {
      request: {
        query: UpdateCardDocument,
        variables: { id, input: { back } },
      },
      error: networkError,
    };
  }
  return {
    request: {
      query: UpdateCardDocument,
      variables: { id, input: { back } },
    },
    result: () => {
      onCalled?.();
      if (errors) {
        return { errors };
      }
      return {
        data: {
          updateCard: {
            __typename: "UpdateCardSuccess" as const,
            card: {
              __typename: "Card" as const,
              id,
              front,
              back,
              userCardState: {
                __typename: "UserCardState" as const,
                due: "2026-04-30T00:00:00Z",
                state: 0,
              },
              cardgroupId,
            },
          },
        },
      };
    },
  };
}

function makePersistMock(
  args: {
    cardgroupId?: string;
    onCalled?: () => void;
    errors?: GraphQLError[];
    networkError?: Error;
  } = {},
): MockedResponse {
  const { cardgroupId = CG_ID, onCalled, errors, networkError } = args;
  if (networkError) {
    return {
      request: {
        query: SetLastViewedCardgroupDocument,
        variables: { cardgroupId },
      },
      error: networkError,
    };
  }
  return {
    request: {
      query: SetLastViewedCardgroupDocument,
      variables: { cardgroupId },
    },
    result: () => {
      onCalled?.();
      if (errors) {
        return { errors };
      }
      return {
        data: {
          setLastViewedCardgroup: {
            __typename: "SetLastViewedCardgroupSuccess" as const,
            user: {
              __typename: "User" as const,
              id: "u-1",
              lastViewedCardgroup: {
                __typename: "Cardgroup" as const,
                id: cardgroupId,
              },
            },
          },
        },
      };
    },
  };
}

function renderClient(
  opts: {
    initialCardgroupId?: string | null;
    forcePickerOpen?: boolean;
    mocks?: MockedResponse[];
    cache?: InMemoryCache;
  } = {},
) {
  const { initialCardgroupId = CG_ID, forcePickerOpen = false, mocks = [], cache } = opts;
  return renderWithIntl(
    <MockedProvider mocks={mocks} cache={cache}>
      <CardsNewClient
        initialCardgroupId={initialCardgroupId}
        forcePickerOpen={forcePickerOpen}
        myCardgroups={myCardgroups}
      />
    </MockedProvider>,
  );
}

async function fillAndSubmit(front: string, back: string) {
  const user = userEvent.setup();
  const frontInput = screen.getByLabelText(/front/i);
  const backInput = screen.getByLabelText(/back/i);
  await user.clear(frontInput);
  await user.type(frontInput, front);
  await user.clear(backInput);
  await user.type(backInput, back);
  await user.click(screen.getByRole("button", { name: /add card/i }));
}

let leakSpy: ReturnType<typeof installApolloMockLeakSpy>;
let consoleWarnSpy: ReturnType<typeof vi.spyOn>;
let consoleErrorSpy: ReturnType<typeof vi.spyOn>;

beforeEach(() => {
  mockPush.mockClear();
  mockReplace.mockClear();
  mockSearchParamsValue = "";
  capturedPickerProps = null;
  leakSpy = installApolloMockLeakSpy({
    operationNames: ["CreateCard", "SetLastViewedCardgroup", "UpdateCard"],
  });
  consoleWarnSpy = vi.spyOn(console, "warn");
  consoleErrorSpy = vi.spyOn(console, "error").mockImplementation(() => {});
});

afterEach(() => {
  // Fake timers left by a failed test can hang later userEvent and Apollo calls.
  vi.useRealTimers();
  leakSpy.assertNoLeaks();
  // Restoring the spies in reverse order would leave the leak spy installed.
  consoleWarnSpy.mockRestore();
  leakSpy.teardown();
  consoleErrorSpy.mockRestore();
});

describe("<CardsNewClient> — navigate-on-success", () => {
  it("calls router.push with default cardgroup edit path after a successful submit (no ?returnTo=)", async () => {
    renderClient({
      mocks: [makeCreateMock({ front: "Hello", back: "Hola" }), makePersistMock()],
    });

    await fillAndSubmit("Hello", "Hola");

    await waitFor(() => {
      expect(mockPush).toHaveBeenCalledWith(`/cardgroups/${CG_ID}/edit`);
    });
  });

  async function expectUnexpectedCreate(payload: { __typename: string } | null) {
    renderClient({
      mocks: [makeCreateMock({ front: "Hello", back: "Hola", unexpectedPayload: payload })],
    });

    await fillAndSubmit("Hello", "Hola");

    expect(await screen.findByRole("alert")).toHaveTextContent("Add failed. Please try again.");
    expect(mockPush).not.toHaveBeenCalled();
    expect(consoleWarnSpy).toHaveBeenCalledWith(
      "[useCardMutations] unexpected createCard payload",
      {
        typename: payload?.__typename ?? null,
        cardgroupId: CG_ID,
      },
    );
  }

  it("does not navigate or record last-viewed when createCard returns null; shows the addFailed banner", async () => {
    await expectUnexpectedCreate(null);
  });

  it("does not navigate when createCard returns an unknown __typename; shows the addFailed banner and warns with the typename", async () => {
    await expectUnexpectedCreate({ __typename: "CreateCardFutureVariant" });
  });

  it("clears the addFailed banner on the next submit", async () => {
    const values = { front: "Hello", back: "Hola" };
    renderClient({
      mocks: [
        makeCreateMock({ ...values, unexpectedPayload: null }),
        { ...makeCreateMock(values), delay: Infinity },
      ],
    });

    await fillAndSubmit(values.front, values.back);
    expect(await screen.findByRole("alert")).toHaveTextContent("Add failed. Please try again.");

    await userEvent.click(screen.getByRole("button", { name: /add card/i }));
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
  });

  it("records the current cardgroup in the cache after creating a card", async () => {
    const persistCalled = vi.fn();
    const cache = new InMemoryCache();
    const writeFragment = vi.spyOn(cache, "writeFragment");
    renderClient({
      cache,
      mocks: [
        makeCreateMock({ front: "Hello", back: "Hola" }),
        makePersistMock({ onCalled: persistCalled }),
      ],
    });

    await fillAndSubmit("Hello", "Hola");

    await waitFor(() => {
      expect(persistCalled).toHaveBeenCalledTimes(1);
      expect(writeFragment).toHaveBeenCalledWith(
        expect.objectContaining({
          id: "User:u-1",
          fragment: LastViewedCardgroupFieldsFragmentDoc,
        }),
      );
      expect(
        cache.readFragment({
          id: "User:u-1",
          fragment: LastViewedCardgroupFieldsFragmentDoc,
        })?.lastViewedCardgroup?.id,
      ).toBe(CG_ID);
    });
  });

  it("logs [cards-new] warning and still calls router.push when setLastViewed rejects", async () => {
    // Replacing the outer spy implementation would silence Apollo unmatched-mock detection.
    renderClient({
      mocks: [
        makeCreateMock({ front: "Hello", back: "Hola" }),
        makePersistMock({
          errors: [
            new GraphQLError("forbidden", {
              extensions: { code: "BAD_USER_INPUT" },
            }),
          ],
        }),
      ],
    });

    await fillAndSubmit("Hello", "Hola");

    await waitFor(() => {
      expect(mockPush).toHaveBeenCalledWith(`/cardgroups/${CG_ID}/edit`);
    });
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();

    await waitFor(() => {
      expect(consoleWarnSpy).toHaveBeenCalledWith("[cards-new] setLastViewedCardgroup failed", {
        cardgroupId: CG_ID,
        name: expect.any(String),
        codes: ["BAD_USER_INPUT"],
      });
    });

    // Raw errors and their messages may expose user input.
    const warnCall = consoleWarnSpy.mock.calls.find(
      (call: unknown[]) => call[0] === "[cards-new] setLastViewedCardgroup failed",
    );
    expect(warnCall).toBeDefined();
    const payload = warnCall?.[1];
    expect(payload).toMatchObject({
      cardgroupId: CG_ID,
      name: expect.any(String),
      codes: expect.arrayContaining(["BAD_USER_INPUT"]),
    });
    expect(payload).not.toHaveProperty("err");
    expect(payload).not.toHaveProperty("message");
  });

  it("does NOT call router.push when createCard rejects; surfaces error banner", async () => {
    renderClient({
      mocks: [
        makeCreateMock({
          front: "Hello",
          back: "Hola",
          errors: [
            new GraphQLError("backend exploded", {
              extensions: { code: "INTERNAL_SERVER_ERROR" },
            }),
          ],
        }),
      ],
    });

    await fillAndSubmit("Hello", "Hola");

    await waitFor(() => {
      expect(screen.getByRole("alert")).toBeInTheDocument();
    });
    expect((screen.getByLabelText(/front/i) as HTMLInputElement).value).toBe("Hello");
    expect((screen.getByLabelText(/back/i) as HTMLInputElement).value).toBe("Hola");
    expect(mockPush).not.toHaveBeenCalled();

    await waitFor(() => {
      expect(consoleErrorSpy).toHaveBeenCalledWith(
        "[useCardMutations] create rejection",
        expect.objectContaining({
          name: expect.any(String),
          cardgroupId: CG_ID,
        }),
      );
    });
  });

  it("renders a Cancel button when currentId is set", () => {
    renderClient({ initialCardgroupId: CG_ID });

    expect(screen.getByRole("button", { name: /cancel/i })).toBeInTheDocument();
  });

  it("Cancel button navigates to /cardgroups/<currentId>/edit when no ?returnTo= is present", async () => {
    const user = userEvent.setup();
    renderClient({ initialCardgroupId: CG_ID });

    await user.click(screen.getByRole("button", { name: /cancel/i }));

    expect(mockPush).toHaveBeenCalledWith(`/cardgroups/${CG_ID}/edit`);
  });

  it("Cancel button navigates to the sanitized ?returnTo= path when present", async () => {
    mockSearchParamsValue = "returnTo=/cardgroups/cg-9/cards";
    const user = userEvent.setup();
    renderClient({ initialCardgroupId: CG_ID });

    await user.click(screen.getByRole("button", { name: /cancel/i }));

    expect(mockPush).toHaveBeenCalledWith("/cardgroups/cg-9/cards");
  });

  it("Cancel button ignores a ?returnTo= that resolves off-origin once the URL parser strips tab/LF/CR", async () => {
    mockSearchParamsValue = "returnTo=%2F%09%2Fevil.com";
    const user = userEvent.setup();
    renderClient({ initialCardgroupId: CG_ID });

    await user.click(screen.getByRole("button", { name: /cancel/i }));

    expect(mockPush).toHaveBeenCalledTimes(1);
    expect(mockPush).toHaveBeenCalledWith(`/cardgroups/${CG_ID}/edit`);
  });

  it("does NOT render a Cancel button when currentId is null", () => {
    renderClient({
      initialCardgroupId: null,
      forcePickerOpen: false,
    });

    expect(screen.queryByRole("button", { name: /cancel/i })).not.toBeInTheDocument();
  });

  it("uses URL cardgroup id (not initialCardgroupId) for setLastViewed and router.push after picker switch", async () => {
    mockSearchParamsValue = "cardgroup=cg-2";

    const persistCalled = vi.fn();
    renderClient({
      initialCardgroupId: CG_ID,
      mocks: [
        makeCreateMock({ cardgroupId: "cg-2", front: "Bonjour", back: "Hello", cardId: "c-fr-1" }),
        makePersistMock({ cardgroupId: "cg-2", onCalled: persistCalled }),
      ],
    });

    expect(screen.getByText("French 101")).toBeInTheDocument();

    await fillAndSubmit("Bonjour", "Hello");

    await waitFor(() => {
      expect(persistCalled).toHaveBeenCalledTimes(1);
    });

    await waitFor(() => {
      expect(mockPush).toHaveBeenCalledWith("/cardgroups/cg-2/edit");
    });
  });
});

describe("<CardsNewClient> — duplicate-front overwrite flow", () => {
  it("shows duplicate dialog with side-by-side comparison when create returns CardDuplicateFrontError", async () => {
    renderClient({
      mocks: [
        makeCreateMock({
          front: "apple",
          back: "new back text",
          duplicate: {
            existingCardId: "existing-id",
            existingBack: "existing back text",
          },
        }),
      ],
    });

    await fillAndSubmit("apple", "new back text");

    await screen.findByText("Card already exists");
    expect(screen.getByText("existing back text")).toBeInTheDocument();
    expect(screen.getByText("new back text")).toBeInTheDocument();
    expect(mockPush).not.toHaveBeenCalled();
    // Routine duplicate collisions should not page operators.
    expect(consoleErrorSpy).not.toHaveBeenCalledWith(
      "[useCardMutations] create rejection",
      expect.anything(),
    );
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
  });

  it("disables confirmation while an overwrite is pending", async () => {
    renderClient({
      mocks: [
        makeCreateMock({
          front: "apple",
          back: "new back text",
          duplicate: { existingCardId: "existing-id", existingBack: "old back text" },
        }),
        { ...makeUpdateMock({ id: "existing-id", back: "new back text" }), delay: Infinity },
      ],
    });

    await fillAndSubmit("apple", "new back text");
    await userEvent.click(await screen.findByRole("button", { name: "Overwrite" }));

    expect(await screen.findByRole("button", { name: "Overwriting…" })).toBeDisabled();
    expect(screen.getByRole("alertdialog")).toBeInTheDocument();
    expect(mockPush).not.toHaveBeenCalled();
  });

  it("confirm overwrite calls updateCard and navigates to the cardgroup edit page", async () => {
    const updateCalled = vi.fn();
    renderClient({
      mocks: [
        makeCreateMock({
          front: "apple",
          back: "new back text",
          duplicate: {
            existingCardId: "existing-id",
            existingBack: "existing back text",
          },
        }),
        makeUpdateMock({
          id: "existing-id",
          back: "new back text",
          onCalled: updateCalled,
        }),
        makePersistMock(),
      ],
    });

    await fillAndSubmit("apple", "new back text");

    const user = userEvent.setup();
    const confirmBtn = await screen.findByRole("button", { name: "Overwrite" });
    await user.click(confirmBtn);

    await waitFor(() => {
      expect(updateCalled).toHaveBeenCalledTimes(1);
    });
    await waitFor(() => {
      expect(screen.queryByText("Card already exists")).not.toBeInTheDocument();
    });
    await waitFor(() => {
      expect(mockPush).toHaveBeenCalledWith(`/cardgroups/${CG_ID}/edit`);
    });
  });

  it("cancel keeps form intact and does not call updateCard", async () => {
    renderClient({
      mocks: [
        makeCreateMock({
          front: "apple",
          back: "new back text",
          duplicate: {
            existingCardId: "existing-id",
            existingBack: "existing back text",
          },
        }),
      ],
    });

    await fillAndSubmit("apple", "new back text");

    const user = userEvent.setup();
    const dialogTitle = await screen.findByText("Card already exists");
    const dialogEl = dialogTitle.closest<HTMLElement>('[role="alertdialog"]');
    if (!dialogEl) throw new Error("alertdialog not found");
    const cancelBtn = within(dialogEl).getByRole("button", { name: "Cancel" });
    await user.click(cancelBtn);

    await waitFor(() => {
      expect(screen.queryByText("Card already exists")).not.toBeInTheDocument();
    });
    expect((screen.getByLabelText(/front/i) as HTMLInputElement).value).toBe("apple");
    expect((screen.getByLabelText(/back/i) as HTMLInputElement).value).toBe("new back text");
    expect(mockPush).not.toHaveBeenCalled();
  });

  it("overwrite mutation error keeps dialog open and surfaces inline error", async () => {
    renderClient({
      mocks: [
        makeCreateMock({
          front: "apple",
          back: "new back text",
          duplicate: {
            existingCardId: "existing-id",
            existingBack: "existing back text",
          },
        }),
        makeUpdateMock({
          id: "existing-id",
          back: "new back text",
          networkError: new Error("network failure"),
        }),
      ],
    });

    await fillAndSubmit("apple", "new back text");

    const user = userEvent.setup();
    const confirmBtn = await screen.findByRole("button", { name: "Overwrite" });
    await user.click(confirmBtn);

    await waitFor(() => {
      expect(screen.getByRole("alert")).toBeInTheDocument();
    });
    expect(screen.getByText("Card already exists")).toBeInTheDocument();
    expect((screen.getByLabelText(/front/i) as HTMLInputElement).value).toBe("apple");
    expect((screen.getByLabelText(/back/i) as HTMLInputElement).value).toBe("new back text");
    expect(mockPush).not.toHaveBeenCalled();
    await waitFor(() => {
      expect(consoleErrorSpy).toHaveBeenCalledWith(
        "[useCardMutations] overwrite rejection",
        expect.objectContaining({
          name: expect.any(String),
          cardId: "existing-id",
        }),
      );
    });
  });

  it("shows field-level error from updateCard back validator inline in the dialog", async () => {
    const backValidatorMessage = "back must be at most 4096 characters";
    renderClient({
      mocks: [
        makeCreateMock({
          front: "apple",
          back: "new back text",
          duplicate: {
            existingCardId: "existing-id",
            existingBack: "existing back text",
          },
        }),
        makeUpdateMock({
          id: "existing-id",
          back: "new back text",
          errors: [
            new GraphQLError(backValidatorMessage, {
              extensions: { code: "BAD_USER_INPUT", field: "back" },
            }),
          ],
        }),
      ],
    });

    await fillAndSubmit("apple", "new back text");

    const user = userEvent.setup();
    const confirmBtn = await screen.findByRole("button", { name: "Overwrite" });
    await user.click(confirmBtn);

    await waitFor(() => {
      expect(screen.getByText(enMessages.Validation.rejected)).toBeInTheDocument();
      expect(screen.queryByText(backValidatorMessage)).not.toBeInTheDocument();
    });
    expect(screen.getByText("Card already exists")).toBeInTheDocument();
    expect(screen.queryByText("Overwrite failed. Please try again.")).not.toBeInTheDocument();
  });

  it("overwrite returns InputValidationError union variant — dialog stays open with the overwrite failure copy", async () => {
    const validationMessage = "back must not be empty";
    renderClient({
      mocks: [
        makeCreateMock({
          front: "apple",
          back: "new back text",
          duplicate: {
            existingCardId: "existing-id",
            existingBack: "existing back text",
          },
        }),
        {
          request: {
            query: UpdateCardDocument,
            variables: { id: "existing-id", input: { back: "new back text" } },
          },
          result: {
            data: {
              updateCard: {
                __typename: "InputValidationError" as const,
                field: "back",
                message: validationMessage,
              },
            },
          },
        },
      ],
    });

    await fillAndSubmit("apple", "new back text");

    const user = userEvent.setup();
    const confirmBtn = await screen.findByRole("button", { name: "Overwrite" });
    await user.click(confirmBtn);

    await waitFor(() => {
      expect(screen.getByText(enMessages.Cards.overwriteFailed)).toBeInTheDocument();
      expect(screen.queryByText(validationMessage)).not.toBeInTheDocument();
    });
    expect(screen.getByText("Card already exists")).toBeInTheDocument();
    expect(screen.getByText("existing back text")).toBeInTheDocument();
    expect(screen.getByText("new back text")).toBeInTheDocument();
    expect(mockPush).not.toHaveBeenCalled();
  });
});

describe("<CardsNewClient> — CardgroupPickerSheet prop wiring", () => {
  it('passes createReturnTo="/cards/new" to CardgroupPickerSheet', () => {
    renderClient({ initialCardgroupId: CG_ID });

    expect(capturedPickerProps).not.toBeNull();
    expect(capturedPickerProps?.createReturnTo).toBe("/cards/new");
  });

  it("onSelect calls router.replace with the new cardgroup path and scroll:false (no ?returnTo=)", () => {
    renderClient({ initialCardgroupId: CG_ID, forcePickerOpen: false });

    expect(capturedPickerProps).not.toBeNull();
    capturedPickerProps?.onSelect("cg-2");

    expect(mockReplace).toHaveBeenCalledWith("/cards/new?cardgroup=cg-2", { scroll: false });
    expect(mockReplace).not.toHaveBeenCalledWith(
      expect.stringContaining("returnTo="),
      expect.anything(),
    );
  });

  it("onSelect preserves the existing ?returnTo= query param when switching cardgroups", () => {
    mockSearchParamsValue = "cardgroup=cg-1&returnTo=/learn/cg-1";
    renderClient({ initialCardgroupId: CG_ID, forcePickerOpen: false });

    expect(capturedPickerProps).not.toBeNull();
    capturedPickerProps?.onSelect("cg-2");

    expect(mockReplace).toHaveBeenCalledWith("/cards/new?cardgroup=cg-2&returnTo=%2Flearn%2Fcg-1", {
      scroll: false,
    });
  });

  it("onSelect does NOT include ?returnTo= when the returnTo param is an external URL (blocked by sanitizeReturnTo)", () => {
    mockSearchParamsValue = "cardgroup=cg-1&returnTo=https://evil.example.com";
    renderClient({ initialCardgroupId: CG_ID, forcePickerOpen: false });

    expect(capturedPickerProps).not.toBeNull();
    capturedPickerProps?.onSelect("cg-2");

    expect(mockReplace).toHaveBeenCalledWith("/cards/new?cardgroup=cg-2", { scroll: false });
    expect(mockReplace).not.toHaveBeenCalledWith(
      expect.stringContaining("evil.example.com"),
      expect.anything(),
    );
  });

  it("onSelect re-encodes the canonical sanitized return path, not the raw ?returnTo= value", () => {
    mockSearchParamsValue = "cardgroup=cg-1&returnTo=/a/../learn/abc";
    renderClient({ initialCardgroupId: CG_ID, forcePickerOpen: false });

    capturedPickerProps?.onSelect("cg-2");

    expect(mockReplace).toHaveBeenCalledWith("/cards/new?cardgroup=cg-2&returnTo=%2Flearn%2Fabc", {
      scroll: false,
    });
  });

  it("passes open=true to CardgroupPickerSheet when forcePickerOpen is true", () => {
    renderClient({ initialCardgroupId: null, forcePickerOpen: true });

    expect(capturedPickerProps?.open).toBe(true);
  });

  it("passes open=false to CardgroupPickerSheet when forcePickerOpen is false", () => {
    renderClient({ initialCardgroupId: CG_ID, forcePickerOpen: false });

    expect(capturedPickerProps?.open).toBe(false);
  });
});

describe("<CardsNewClient> — ?returnTo= navigation", () => {
  it("pushes to the sanitized ?returnTo= path after a successful create", async () => {
    mockSearchParamsValue = `cardgroup=${CG_ID}&returnTo=/learn/abc`;

    renderClient({
      mocks: [makeCreateMock({ front: "Hello", back: "Hola" }), makePersistMock()],
    });

    await fillAndSubmit("Hello", "Hola");

    await waitFor(() => {
      expect(mockPush).toHaveBeenCalledWith("/learn/abc");
    });
  });

  it("pushes the canonical sanitized form, not the raw ?returnTo= value", async () => {
    mockSearchParamsValue = `cardgroup=${CG_ID}&returnTo=/a/../learn/abc`;

    renderClient({
      mocks: [makeCreateMock({ front: "Hello", back: "Hola" }), makePersistMock()],
    });

    await fillAndSubmit("Hello", "Hola");

    await waitFor(() => {
      expect(mockPush).toHaveBeenCalledWith("/learn/abc");
    });
    expect(mockPush).not.toHaveBeenCalledWith("/a/../learn/abc");
  });

  it("falls back to /cardgroups/<id>/edit when ?returnTo= is an external URL (open-redirect blocked)", async () => {
    mockSearchParamsValue = `cardgroup=${CG_ID}&returnTo=https://evil.example.com`;

    renderClient({
      mocks: [makeCreateMock({ front: "Hello", back: "Hola" }), makePersistMock()],
    });

    await fillAndSubmit("Hello", "Hola");

    await waitFor(() => {
      expect(mockPush).toHaveBeenCalledWith(`/cardgroups/${CG_ID}/edit`);
    });
    expect(mockPush).not.toHaveBeenCalledWith("https://evil.example.com");
  });
});
