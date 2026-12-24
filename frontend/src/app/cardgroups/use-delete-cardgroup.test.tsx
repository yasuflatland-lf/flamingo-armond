// @vitest-environment happy-dom
import { InMemoryCache } from "@apollo/client";
import type { MockedResponse } from "@apollo/client/testing";
import { MockedProvider } from "@apollo/client/testing/react";
import { act, fireEvent, screen } from "@testing-library/react";
import { GraphQLError } from "graphql";
import { toast } from "sonner";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { CARDGROUPS_DEFAULT_VARS } from "@/features/cardgroups/documents";
import { MyCardgroupsConnectionDocument } from "@/generated/graphql";
import { UndoDeleteProvider } from "@/lib/undo-delete";
import { renderWithIntl } from "@/test/render-with-intl";
import enMessages from "../../../messages/en.json";
import { DeleteCardgroupMutation } from "./queries";
import { useDeleteCardgroup } from "./use-delete-cardgroup";

const { pathname } = vi.hoisted(() => ({ pathname: vi.fn() }));

vi.mock("next/navigation", () => ({ usePathname: pathname }));
let undoAction: (() => void) | undefined;

vi.mock("sonner", () => ({
  toast: Object.assign(
    vi.fn((_label: string, options: { action: { onClick: () => void } }) => {
      undoAction = options.action.onClick;
      return "undo-toast";
    }),
    { dismiss: vi.fn(), error: vi.fn() },
  ),
}));

const target = { id: "target", name: "Vocabulary" };
const variants = [
  { search: null, ids: ["a", target.id, "b"] },
  { search: "vocab", ids: [target.id, "b"] },
  { search: "words", ids: ["a", "b", target.id] },
  { search: "math", ids: ["c"] },
] as const;

function seedVariants(cache: InMemoryCache) {
  for (const { search, ids } of variants) {
    cache.writeQuery({
      query: MyCardgroupsConnectionDocument,
      variables: { ...CARDGROUPS_DEFAULT_VARS, search },
      data: {
        myCardgroupsConnection: {
          __typename: "CardgroupConnection",
          totalCount: ids.length,
          pageInfo: {
            __typename: "PageInfo",
            hasNextPage: false,
            hasPreviousPage: false,
            startCursor: null,
            endCursor: null,
          },
          edges: ids.map((id) => ({
            __typename: "CardgroupEdge" as const,
            cursor: `opaque:${id}`,
            node: {
              __typename: "Cardgroup" as const,
              id,
              name: id === target.id ? target.name : id,
              updatedAt: "2024-06-15T10:00:00.000Z",
            },
          })),
        },
      },
    });
  }
}

function readVariant(cache: InMemoryCache, search: string | null) {
  return cache.readQuery({
    query: MyCardgroupsConnectionDocument,
    variables: { ...CARDGROUPS_DEFAULT_VARS, search },
  })?.myCardgroupsConnection;
}

function expectVariant(cache: InMemoryCache, search: string | null, ids: readonly string[]) {
  const connection = readVariant(cache, search);
  expect(connection?.edges.map((edge) => edge.node.id)).toEqual(ids);
  expect(connection?.totalCount).toBe(ids.length);
}

function DeleteButton() {
  const { deleteCardgroup } = useDeleteCardgroup();
  return (
    <button type="button" onClick={() => deleteCardgroup(target)}>
      Delete deck
    </button>
  );
}

function setup(mocks: MockedResponse[] = [], seed = true) {
  const cache = new InMemoryCache();
  if (seed) seedVariants(cache);
  const ui = (showDelete: boolean) => (
    <MockedProvider cache={cache} mocks={mocks}>
      <UndoDeleteProvider>{showDelete && <DeleteButton />}</UndoDeleteProvider>
    </MockedProvider>
  );
  const { rerender } = renderWithIntl(ui(true));

  return {
    cache,
    deleteDeck: () => fireEvent.click(screen.getByRole("button", { name: "Delete deck" })),
    navigate: () => {
      pathname.mockReturnValue("/cardgroups");
      rerender(ui(false));
    },
  };
}

function successMock() {
  const requested = vi.fn((variables: { id: string }) => variables.id === target.id);
  const mock: MockedResponse = {
    request: { query: DeleteCardgroupMutation, variables: requested },
    delay: 0,
    result: { data: { deleteCardgroup: true } },
  };
  return { mock, requested };
}

describe("useDeleteCardgroup", () => {
  beforeEach(() => {
    vi.useFakeTimers();
    vi.clearAllMocks();
    undoAction = undefined;
    pathname.mockReturnValue("/cardgroups/target/edit");
  });

  afterEach(() => {
    vi.useRealTimers();
  });

  it("removes the deck from every cached variant (default and two searches) and leaves unaffected variants untouched", () => {
    const { cache, deleteDeck } = setup();
    const unaffected = readVariant(cache, "math");
    deleteDeck();

    for (const { search, ids } of variants) {
      expectVariant(
        cache,
        search,
        ids.filter((id) => id !== target.id),
      );
    }
    expect(readVariant(cache, "math")).toBe(unaffected);
    expect(cache.extract()[`Cardgroup:${target.id}`]).toBeDefined();
  });

  it("undo reinserts the deck at its original index in each variant it was removed from", () => {
    const { cache, deleteDeck } = setup();
    deleteDeck();

    expect(undoAction).toBeTypeOf("function");
    act(() => undoAction?.());

    for (const { search, ids } of variants) expectVariant(cache, search, ids);
  });

  it("commit success evicts the Cardgroup entity and removes edges fetched during the window", async () => {
    const { mock, requested } = successMock();
    const { cache, deleteDeck } = setup([mock]);
    deleteDeck();
    seedVariants(cache);

    await act(() => vi.advanceTimersByTimeAsync(5100));

    expect(requested).toHaveBeenCalledOnce();
    expect(cache.extract()[`Cardgroup:${target.id}`]).toBeUndefined();
    for (const { search, ids } of variants) {
      expectVariant(
        cache,
        search,
        ids.filter((id) => id !== target.id),
      );
    }
  });

  it.each([
    [
      new GraphQLError("Forbidden", { extensions: { code: "FORBIDDEN" } }),
      enMessages.Errors.forbidden,
    ],
    [
      new GraphQLError("Invalid ID", { extensions: { code: "BAD_USER_INPUT", field: "id" } }),
      enMessages.Errors.notFound,
    ],
    [
      new GraphQLError("Invalid payload", {
        extensions: { code: "BAD_USER_INPUT", field: "payload" },
      }),
      enMessages.Cardgroups.deleteReloadError,
    ],
  ])(
    "commit failure restores the deck and shows the error toast for %s",
    async (error, message) => {
      const { cache, deleteDeck } = setup([
        {
          request: { query: DeleteCardgroupMutation, variables: { id: target.id } },
          delay: 0,
          result: { errors: [error] },
        },
      ]);
      deleteDeck();

      await act(() => vi.advanceTimersByTimeAsync(5100));

      for (const { search, ids } of variants) expectVariant(cache, search, ids);
      expect(toast.error).toHaveBeenCalledWith(message);
      expect(toast.error).not.toHaveBeenCalledWith(error.message);
    },
  );

  it("a pathname change does not commit the delete early, even with a cold list cache", async () => {
    const { mock, requested } = successMock();
    const { deleteDeck, navigate } = setup([mock], false);
    deleteDeck();
    navigate();

    await act(() => vi.advanceTimersByTimeAsync(4999));
    expect(requested).not.toHaveBeenCalled();
    await act(() => vi.advanceTimersByTimeAsync(1));
    expect(requested).toHaveBeenCalledOnce();
  });
});
