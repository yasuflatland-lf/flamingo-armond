// @vitest-environment happy-dom
import { InMemoryCache } from "@apollo/client";
import type { MockedResponse } from "@apollo/client/testing";
import { MockedProvider } from "@apollo/client/testing/react";
import { act, renderHook } from "@testing-library/react";
import { GraphQLError } from "graphql";
import { createElement, type ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { CARDGROUPS_DEFAULT_VARS } from "@/features/cardgroups/documents";
import {
  MyCardgroupsConnectionDocument,
  SeedDefaultStarterCardgroupsDocument,
} from "@/generated/graphql";
import type { SeedDefaultStartersOutcome } from "./use-seed-default-starters";
import { useSeedDefaultStarters } from "./use-seed-default-starters";

function cardgroupNode(id: string, name = "Deck A") {
  return {
    __typename: "Cardgroup" as const,
    id,
    name,
    updatedAt: "2024-01-01T00:00:00Z",
  };
}

function render(mocks: MockedResponse[], cache = new InMemoryCache()) {
  return renderHook(() => useSeedDefaultStarters(), {
    wrapper: ({ children }: { children: ReactNode }) =>
      createElement(MockedProvider, { mocks, cache }, children),
  });
}

function readConnection(cache: InMemoryCache) {
  return cache.readQuery({
    query: MyCardgroupsConnectionDocument,
    variables: CARDGROUPS_DEFAULT_VARS,
  });
}

afterEach(() => {
  vi.restoreAllMocks();
});

describe("useSeedDefaultStarters", () => {
  it("returns { status: 'success', count } and prepends each cardgroup edge on success", async () => {
    const cg1 = cardgroupNode("cg-1", "English Basics");
    const cg2 = cardgroupNode("cg-2", "JLPT N4");
    const cache = new InMemoryCache();
    const mocks: MockedResponse[] = [
      {
        request: { query: SeedDefaultStarterCardgroupsDocument, variables: {} },
        result: {
          data: {
            seedDefaultStarterCardgroups: {
              __typename: "SeedDefaultStartersPayload",
              cardgroups: [cg1, cg2],
            },
          },
        },
      },
    ];
    const { result } = render(mocks, cache);

    let outcome: SeedDefaultStartersOutcome | undefined;
    await act(async () => {
      outcome = await result.current.seedDefaultStarters();
    });

    expect(outcome).toEqual({ status: "success", count: 2 });

    const connection = readConnection(cache);
    expect(connection).not.toBeNull();
    const edges = (connection as { myCardgroupsConnection: { edges: { node: { id: string } }[] } })
      ?.myCardgroupsConnection?.edges;
    expect(edges).toHaveLength(2);
    expect(edges?.[0]?.node?.id).toBe("cg-2");
    expect(edges?.[1]?.node?.id).toBe("cg-1");
  });

  it("returns { status: 'success', count: 0 } when no default starters exist", async () => {
    const cache = new InMemoryCache();
    const mocks: MockedResponse[] = [
      {
        request: { query: SeedDefaultStarterCardgroupsDocument, variables: {} },
        result: {
          data: {
            seedDefaultStarterCardgroups: {
              __typename: "SeedDefaultStartersPayload",
              cardgroups: [],
            },
          },
        },
      },
    ];
    const { result } = render(mocks, cache);

    let outcome: SeedDefaultStartersOutcome | undefined;
    await act(async () => {
      outcome = await result.current.seedDefaultStarters();
    });

    expect(outcome).toEqual({ status: "success", count: 0 });
    expect(readConnection(cache)).toBeNull();
  });

  it("returns { status: 'auth', kind: 'unauthenticated' } on UNAUTHENTICATED error", async () => {
    const mocks: MockedResponse[] = [
      {
        request: { query: SeedDefaultStarterCardgroupsDocument, variables: {} },
        result: {
          errors: [
            new GraphQLError("Unauthenticated", {
              extensions: { code: "UNAUTHENTICATED" },
            }),
          ],
        },
      },
    ];
    const { result } = render(mocks);

    let outcome: SeedDefaultStartersOutcome | undefined;
    await act(async () => {
      outcome = await result.current.seedDefaultStarters();
    });

    expect(outcome).toEqual({ status: "auth", kind: "unauthenticated" });
  });

  it("returns { status: 'rejected' } on a transport error", async () => {
    const consoleWarnSpy = vi.spyOn(console, "warn").mockImplementation(() => {});
    const mocks: MockedResponse[] = [
      {
        request: { query: SeedDefaultStarterCardgroupsDocument, variables: {} },
        error: new Error("Network error"),
      },
    ];
    const { result } = render(mocks);

    let outcome: SeedDefaultStartersOutcome | undefined;
    await act(async () => {
      outcome = await result.current.seedDefaultStarters();
    });

    expect(outcome).toEqual({ status: "rejected" });
    expect(consoleWarnSpy).toHaveBeenCalledWith(
      expect.stringContaining("[useSeedDefaultStarters]"),
      expect.anything(),
    );
  });
});
