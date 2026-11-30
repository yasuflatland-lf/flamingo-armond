// @vitest-environment happy-dom
import { InMemoryCache } from "@apollo/client";
import type { MockedResponse } from "@apollo/client/testing";
import { MockedProvider } from "@apollo/client/testing/react";
import { act, renderHook } from "@testing-library/react";
import type { ReactNode } from "react";
import { describe, expect, it, vi } from "vitest";
import { cardsDefaultVars } from "@/app/cardgroups/[id]/edit/cards/queries";
import { CARD_ADD_CONFIG } from "@/app/cardgroups/[id]/edit/cards/use-add-card-mutations";
import { CardsByCardgroupConnectionDocument, CreateCardDocument } from "@/generated/graphql";
import { useEntityCardAdd } from "./use-entity-card-add";

const ownerId = "cardgroup-1";
const values = { front: "Hello", back: "World" };
const request = {
  query: CreateCardDocument,
  variables: { input: { cardgroupId: ownerId, ...values } },
};

function setup(search: string | undefined, mock: MockedResponse) {
  const cache = new InMemoryCache();
  const defaultVariables = cardsDefaultVars(ownerId);
  const activeVariables = search === undefined ? undefined : { ...defaultVariables, search };
  const query = CardsByCardgroupConnectionDocument;

  function seed(variables: typeof defaultVariables) {
    cache.writeQuery({
      query,
      variables,
      data: {
        cardsByCardgroupConnection: {
          __typename: "CardConnection",
          edges: [],
          pageInfo: {
            __typename: "PageInfo",
            hasNextPage: false,
            hasPreviousPage: false,
            startCursor: null,
            endCursor: null,
          },
          totalCount: 0,
        },
      },
    });
  }

  seed(defaultVariables);
  if (activeVariables) seed(activeVariables);

  function wrapper({ children }: { children: ReactNode }) {
    return (
      <MockedProvider cache={cache} mocks={[mock]}>
        {children}
      </MockedProvider>
    );
  }

  const { result } = renderHook(() => useEntityCardAdd(CARD_ADD_CONFIG, { activeVariables }), {
    wrapper,
  });

  return {
    result,
    readDefault: () =>
      cache.readQuery({ query, variables: defaultVariables })?.cardsByCardgroupConnection,
    readActive: () =>
      cache.readQuery({ query, variables: activeVariables })?.cardsByCardgroupConnection,
  };
}

describe("useEntityCardAdd", () => {
  it.each([
    { search: undefined, activeCount: undefined },
    { search: " WORLD ", activeCount: 1 },
    { search: "missing", activeCount: 0 },
  ])(
    "writes to the default connection and respects active search $search",
    async ({ search, activeCount }) => {
      const { result, readDefault, readActive } = setup(search, {
        request,
        result: {
          data: {
            createCard: {
              __typename: "CreateCardSuccess",
              card: {
                __typename: "Card",
                id: "card-1",
                ...values,
                userCardState: {
                  __typename: "UserCardState",
                  due: "2026-05-23T00:00:00Z",
                  state: 0,
                },
                cardgroupId: ownerId,
              },
            },
          },
        },
      });

      await act(async () => {
        await expect(result.current.createCard(ownerId, values)).resolves.toEqual({
          status: "success",
        });
      });

      expect(readDefault()).toMatchObject({
        totalCount: 1,
        edges: [{ node: { id: "card-1" } }],
      });
      if (activeCount !== undefined) expect(readActive()?.totalCount).toBe(activeCount);
    },
  );

  it("returns the existing card details without inserting a card for a duplicate payload", async () => {
    const { result, readDefault } = setup(undefined, {
      request,
      result: {
        data: {
          createCard: {
            __typename: "CardDuplicateFrontError",
            message: "Already exists",
            existingCardId: "existing-card",
            existingBack: "Existing answer",
          },
        },
      },
    });

    await act(async () => {
      await expect(result.current.createCard(ownerId, values)).resolves.toEqual({
        status: "duplicate",
        existingCardId: "existing-card",
        existingBack: "Existing answer",
      });
    });

    expect(readDefault()?.totalCount).toBe(0);
  });

  it("returns an unexpected outcome when the create payload is missing", async () => {
    const warn = vi.spyOn(console, "warn").mockImplementation(() => {});
    try {
      const { result, readDefault } = setup(undefined, {
        request,
        result: { data: { createCard: null } },
      });

      await act(async () => {
        await expect(result.current.createCard(ownerId, values)).resolves.toEqual({
          status: "unexpected",
        });
      });

      expect(readDefault()?.totalCount).toBe(0);
    } finally {
      warn.mockRestore();
    }
  });

  it("returns the rejection reason and exposes the mutation error until reset", async () => {
    const error = new Error("network failure");
    const log = vi.spyOn(console, "error").mockImplementation(() => {});
    try {
      const { result, readDefault } = setup(undefined, { request, error });
      await act(async () => {
        const outcome = await result.current.createCard(ownerId, values);
        expect(outcome.status).toBe("rejected");
        if (outcome.status === "rejected") expect(outcome.error).toBe(error);
      });
      expect(result.current.createError).toBe(error);
      expect(readDefault()?.totalCount).toBe(0);

      act(() => result.current.resetCreateCard());

      expect(result.current.createError).toBeUndefined();
    } finally {
      log.mockRestore();
    }
  });
});
