// @vitest-environment happy-dom
import { InMemoryCache } from "@apollo/client";
import type { MockedResponse } from "@apollo/client/testing";
import { MockedProvider } from "@apollo/client/testing/react";
import { act, renderHook } from "@testing-library/react";
import { NextIntlClientProvider } from "next-intl";
import type { ReactNode } from "react";
import { describe, expect, it, vi } from "vitest";
import { cardsDefaultVars } from "@/features/cards/documents";
import { useCardMutations } from "@/features/cards/use-card-mutations";
import { DeleteCardDocument, UpdateCardDocument } from "@/generated/graphql";
import { UndoDeleteProvider, useUndoDelete } from "@/lib/undo-delete";
import enMessages from "../../../messages/en.json";

vi.mock("next/navigation", () => ({ usePathname: () => "/test" }));
vi.mock("sonner", () => ({ toast: vi.fn() }));

function setupMutation(mock: MockedResponse) {
  const cardgroupId = "cardgroup-1";
  const queryVariables = cardsDefaultVars(cardgroupId);
  return renderHook(() => useCardMutations({ cardgroupId, queryVariables }), {
    wrapper: ({ children }) => (
      <NextIntlClientProvider locale="en" messages={enMessages} timeZone="UTC">
        <MockedProvider mocks={[mock]}>
          <UndoDeleteProvider>{children}</UndoDeleteProvider>
        </MockedProvider>
      </NextIntlClientProvider>
    ),
  });
}

describe("useEntityCardMutations", () => {
  it("overwriteBack sends only back in the update input", async () => {
    const { result } = setupMutation({
      request: {
        query: UpdateCardDocument,
        variables: { id: "card-1", input: { back: "New answer" } },
      },
      result: {
        data: {
          updateCard: {
            __typename: "UpdateCardSuccess",
            card: {
              __typename: "Card",
              id: "card-1",
              cardgroupId: "cardgroup-1",
              front: "Hello",
              back: "New answer",
              userCardState: { __typename: "UserCardState", due: "2026-05-23T00:00:00Z", state: 0 },
            },
          },
        },
      },
    });

    await act(async () => {
      await expect(result.current.overwriteBack("card-1", "New answer")).resolves.toEqual({
        status: "success",
      });
    });
  });

  it("schedules a delete from a cold connection without changing the cache", async () => {
    const cache = new InMemoryCache();
    const cardId = "card-1";
    const cardgroupId = "cardgroup-1";
    const queryVariables = cardsDefaultVars(cardgroupId);
    const deleteResult = vi.fn(() => ({ data: { deleteCard: true } }));
    const mocks = [
      { request: { query: DeleteCardDocument, variables: { id: cardId } }, result: deleteResult },
    ];

    function wrapper({ children }: { children: ReactNode }) {
      return (
        <NextIntlClientProvider locale="en" messages={enMessages} timeZone="UTC">
          <MockedProvider cache={cache} mocks={mocks}>
            <UndoDeleteProvider>{children}</UndoDeleteProvider>
          </MockedProvider>
        </NextIntlClientProvider>
      );
    }

    const { result } = renderHook(
      () => ({
        ...useCardMutations({ cardgroupId, queryVariables }),
        ...useUndoDelete(),
      }),
      { wrapper },
    );
    const beforeDelete = cache.extract();

    act(() => result.current.deleteRow(cardId, "Card deleted"));

    expect(result.current.pendingCount()).toBe(1);
    expect(cache.extract()).toEqual(beforeDelete);
    expect(deleteResult).not.toHaveBeenCalled();

    await act(() => result.current.flushPendingDeletes());

    expect(deleteResult).toHaveBeenCalledOnce();
    expect(result.current.deleteRowError).toBeNull();
  });
});
