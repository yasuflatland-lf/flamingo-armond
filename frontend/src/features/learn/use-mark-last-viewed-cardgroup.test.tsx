// @vitest-environment happy-dom
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { InMemoryCache } from "@apollo/client";
import type { MockedResponse } from "@apollo/client/testing";
import { MockedProvider } from "@apollo/client/testing/react";
import { renderHook, waitFor } from "@testing-library/react";
import { GraphQLError } from "graphql";
import type { PropsWithChildren } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { installApolloMockLeakSpy } from "../../../__tests__/utils/mock-apollo-paginated";
import { LastViewedCardgroupFieldsFragment, SetLastViewedCardgroupMutation } from "./documents";
import { useMarkLastViewedCardgroup } from "./use-mark-last-viewed-cardgroup";

const CG_ID = "cg-1";
const USER_ID = "u-1";
const LOG_SCOPE = "[learn]";
const request = { query: SetLastViewedCardgroupMutation, variables: { cardgroupId: CG_ID } };

function makeSuccessMock(cardgroupId: string) {
  return {
    request: { ...request, variables: { cardgroupId } },
    result: vi.fn(() => ({
      data: {
        setLastViewedCardgroup: {
          __typename: "SetLastViewedCardgroupSuccess",
          user: {
            __typename: "User",
            id: USER_ID,
            lastViewedCardgroup: { __typename: "Cardgroup", id: cardgroupId },
          },
        },
      },
    })),
  };
}

function renderMarkLastViewed(
  mocks: MockedResponse[],
  { cache = new InMemoryCache(), reactStrictMode = false } = {},
) {
  return renderHook(({ cardgroupId }) => useMarkLastViewedCardgroup(cardgroupId, LOG_SCOPE), {
    initialProps: { cardgroupId: CG_ID },
    reactStrictMode,
    wrapper: ({ children }: PropsWithChildren) => (
      <MockedProvider mocks={mocks} cache={cache}>
        {children}
      </MockedProvider>
    ),
  });
}

describe("useMarkLastViewedCardgroup", () => {
  let leakSpy: ReturnType<typeof installApolloMockLeakSpy>;
  let consoleWarnSpy: ReturnType<typeof vi.spyOn>;

  beforeEach(() => {
    leakSpy = installApolloMockLeakSpy({ operationNames: ["SetLastViewedCardgroup"] });
    // Forward warnings to the leak spy so unmatched requests still fail the test.
    consoleWarnSpy = vi.spyOn(console, "warn");
  });

  afterEach(() => {
    consoleWarnSpy.mockRestore();
    leakSpy.assertNoLeaks();
    leakSpy.teardown();
  });

  it("writes the last-viewed fragment to the Apollo cache on success", async () => {
    const cache = new InMemoryCache();
    const writeFragment = vi.spyOn(cache, "writeFragment");
    renderMarkLastViewed([makeSuccessMock(CG_ID)], { cache });

    await waitFor(() => {
      expect(writeFragment).toHaveBeenCalledWith(
        expect.objectContaining({
          id: `User:${USER_ID}`,
          fragment: LastViewedCardgroupFieldsFragment,
        }),
      );
      expect(
        cache.readFragment({
          id: `User:${USER_ID}`,
          fragment: LastViewedCardgroupFieldsFragment,
        })?.lastViewedCardgroup?.id,
      ).toBe(CG_ID);
    });
  });

  it("warns without writing to the cache on InputValidationError", async () => {
    const cache = new InMemoryCache();
    const writeFragment = vi.spyOn(cache, "writeFragment");
    renderMarkLastViewed(
      [
        {
          request,
          result: {
            data: {
              setLastViewedCardgroup: {
                __typename: "InputValidationError",
                field: "cardgroupId",
                message: "cardgroup not found or not owned",
              },
            },
          },
        },
      ],
      { cache },
    );

    await waitFor(() => {
      expect(consoleWarnSpy).toHaveBeenCalledWith(
        "[learn] setLastViewedCardgroup non-success variant",
        {
          typename: "InputValidationError",
        },
      );
    });
    expect(writeFragment).not.toHaveBeenCalled();
  });

  it("warns when the mutation returns a null payload", async () => {
    renderMarkLastViewed([{ request, result: { data: { setLastViewedCardgroup: null } } }]);

    await waitFor(() => {
      expect(consoleWarnSpy).toHaveBeenCalledWith(
        "[learn] setLastViewedCardgroup returned null payload",
      );
    });
  });

  it.each([
    [
      "a GraphQL error",
      {
        request,
        result: {
          errors: [new GraphQLError("forbidden", { extensions: { code: "BAD_USER_INPUT" } })],
        },
      },
      ["BAD_USER_INPUT"],
    ],
    ["a network error", { request, error: new Error("network failure") }, []],
  ] as const)("warns without the raw message on %s", async (_, mock, codes) => {
    renderMarkLastViewed([mock]);

    await waitFor(() => {
      expect(consoleWarnSpy).toHaveBeenCalledWith("[learn] setLastViewedCardgroup failed", {
        cardgroupId: CG_ID,
        name: expect.any(String),
        codes,
      });
    });
  });

  it("fires once when StrictMode replays the mount effect", async () => {
    const mock = makeSuccessMock(CG_ID);
    renderMarkLastViewed([mock], { reactStrictMode: true });

    await waitFor(() => {
      expect(mock.result).toHaveBeenCalledOnce();
    });
  });

  it("fires again when cardgroupId changes", async () => {
    const first = makeSuccessMock(CG_ID);
    const second = makeSuccessMock("cg-2");
    const { rerender } = renderMarkLastViewed([first, second]);

    await waitFor(() => {
      expect(first.result).toHaveBeenCalledExactlyOnceWith({ cardgroupId: CG_ID });
    });

    rerender({ cardgroupId: "cg-2" });

    await waitFor(() => {
      expect(second.result).toHaveBeenCalledExactlyOnceWith({ cardgroupId: "cg-2" });
    });
  });

  it("does not carry optimisticResponse in the persist mutation", () => {
    // Typed error variants must leave the cache alone. The source guard checks
    // mutation options, and the behavioral cases above check writes and warnings.
    const source = readFileSync(
      join(process.cwd(), "src/features/learn/use-mark-last-viewed-cardgroup.ts"),
      "utf8",
    );
    const mutationStart = source.indexOf(".mutate({");
    expect(mutationStart).toBeGreaterThan(-1);

    const catchStart = source.indexOf(".catch(", mutationStart);
    expect(catchStart).toBeGreaterThan(-1);

    const mutationBlock = source.slice(mutationStart, catchStart);
    expect(mutationBlock).toContain("mutation: SetLastViewedCardgroupMutation");
    expect(mutationBlock).not.toMatch(/\boptimisticResponse\s*:/);
  });
});
