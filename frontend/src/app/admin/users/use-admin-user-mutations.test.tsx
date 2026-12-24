// @vitest-environment happy-dom
import { InMemoryCache } from "@apollo/client";
import type { MockedResponse } from "@apollo/client/testing";
import { MockedProvider } from "@apollo/client/testing/react";
import { act, renderHook } from "@testing-library/react";
import { GraphQLError } from "graphql";
import { createElement, type ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { AdminUsersQuery as AdminUsersQueryResult } from "@/generated/graphql";
import { LIST_PAGE_SIZE } from "@/lib/pagination/page-size";
import { AdminDeleteUserMutation, AdminUsersQuery } from "./queries";
import { useAdminUserMutations } from "./use-admin-user-mutations";

const USERS_VARS = { first: LIST_PAGE_SIZE, search: null };

// Opaque cursors expose filters that compare a cursor with a raw user ID.
function userEdge(id: string) {
  return {
    __typename: "UserEdge" as const,
    cursor: `v1:${btoa(id)}`,
    node: {
      __typename: "User" as const,
      id,
      displayName: `User ${id}`,
      bio: null,
      avatarUrl: null,
      lastSignInAt: null,
    },
  };
}

function seedUsers(cache: InMemoryCache, ids: string[]) {
  cache.writeQuery<AdminUsersQueryResult>({
    query: AdminUsersQuery,
    variables: USERS_VARS,
    data: {
      users: {
        __typename: "UserConnection",
        edges: ids.map(userEdge),
        pageInfo: {
          __typename: "PageInfo",
          hasNextPage: false,
          endCursor: ids[ids.length - 1] ?? null,
        },
        totalCount: ids.length,
      },
    },
  });
}

function readUsers(cache: InMemoryCache): AdminUsersQueryResult | null {
  return cache.readQuery<AdminUsersQueryResult>({ query: AdminUsersQuery, variables: USERS_VARS });
}

function render(mocks: MockedResponse[], cache: InMemoryCache) {
  return renderHook(() => useAdminUserMutations(), {
    wrapper: ({ children }: { children: ReactNode }) =>
      createElement(MockedProvider, { mocks, cache }, children),
  });
}

afterEach(() => {
  vi.restoreAllMocks();
});

describe("useAdminUserMutations.deleteUser", () => {
  it("removes the edge by node id, decrements totalCount, and evicts on success", async () => {
    const cache = new InMemoryCache();
    seedUsers(cache, ["u-1", "u-2"]);
    const mocks: MockedResponse[] = [
      {
        request: { query: AdminDeleteUserMutation, variables: { id: "u-1" } },
        result: { data: { adminDeleteUser: true } },
      },
    ];
    const { result } = render(mocks, cache);

    await act(async () => {
      await result.current.deleteUser("u-1");
    });

    const conn = readUsers(cache);
    expect(conn?.users.totalCount).toBe(1);
    // Fragment masking hides node.id from the generated type.
    expect(conn?.users.edges.map((e) => e.cursor)).toEqual([`v1:${btoa("u-2")}`]);
    expect(cache.extract()["User:u-1"]).toBeUndefined();
  });

  it("re-throws and leaves the cache untouched on FORBIDDEN", async () => {
    const cache = new InMemoryCache();
    seedUsers(cache, ["u-1", "u-2"]);
    const mocks: MockedResponse[] = [
      {
        request: { query: AdminDeleteUserMutation, variables: { id: "u-1" } },
        result: { errors: [new GraphQLError("Forbidden", { extensions: { code: "FORBIDDEN" } })] },
      },
    ];
    const { result } = render(mocks, cache);

    await expect(
      act(async () => {
        await result.current.deleteUser("u-1");
      }),
    ).rejects.toThrow();

    const conn = readUsers(cache);
    expect(conn?.users.totalCount).toBe(2);
    expect(conn?.users.edges.map((e) => e.cursor)).toEqual([
      `v1:${btoa("u-1")}`,
      `v1:${btoa("u-2")}`,
    ]);
  });

  it("throws when the mutation returns false", async () => {
    const cache = new InMemoryCache();
    seedUsers(cache, ["u-1"]);
    const mocks: MockedResponse[] = [
      {
        request: { query: AdminDeleteUserMutation, variables: { id: "u-1" } },
        result: { data: { adminDeleteUser: false } },
      },
    ];
    const { result } = render(mocks, cache);

    await expect(
      act(async () => {
        await result.current.deleteUser("u-1");
      }),
    ).rejects.toThrow("adminDeleteUser returned false");
  });
});
