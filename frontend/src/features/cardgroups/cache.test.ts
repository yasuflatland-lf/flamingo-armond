import { InMemoryCache } from "@apollo/client";
import { describe, expect, it } from "vitest";
import {
  MyCardgroupsConnectionDocument,
  type MyCardgroupsConnectionQuery,
  type MyCardgroupsConnectionQueryVariables,
} from "@/generated/graphql";
import { hasSeededMyCardgroups, markMyCardgroupsSeeded, prependMyCardgroupEdge } from "./cache";

const VARS: MyCardgroupsConnectionQueryVariables = {
  first: 20,
  search: null,
};

type CardgroupNode = MyCardgroupsConnectionQuery["myCardgroupsConnection"]["edges"][number]["node"];

function makeNode(id: string): CardgroupNode {
  return {
    __typename: "Cardgroup",
    id,
    name: `name-${id}`,
    updatedAt: "2026-01-01T00:00:00Z",
  };
}

function makeEdge(id: string) {
  return { __typename: "CardgroupEdge" as const, cursor: `v1:${id}`, node: makeNode(id) };
}

function makeConnection(
  ids: string[],
  totalCount = ids.length,
): MyCardgroupsConnectionQuery["myCardgroupsConnection"] {
  return {
    __typename: "CardgroupConnection",
    edges: ids.map(makeEdge),
    pageInfo: {
      __typename: "PageInfo",
      hasNextPage: false,
      endCursor: ids.at(-1) ? `v1:${ids.at(-1)}` : null,
    },
    totalCount,
  };
}

function seed(
  cache: InMemoryCache,
  connection: MyCardgroupsConnectionQuery["myCardgroupsConnection"],
) {
  cache.writeQuery({
    query: MyCardgroupsConnectionDocument,
    variables: VARS,
    data: { myCardgroupsConnection: connection },
  });
}

function read(cache: InMemoryCache) {
  return cache.readQuery({ query: MyCardgroupsConnectionDocument, variables: VARS });
}

it("hasSeededMyCardgroups is false for a new cache and true after markMyCardgroupsSeeded", () => {
  const cache = new InMemoryCache();
  expect(hasSeededMyCardgroups(cache)).toBe(false);
  markMyCardgroupsSeeded(cache);
  expect(hasSeededMyCardgroups(cache)).toBe(true);
});

it("the seeded mark belongs to one cache only", () => {
  const first = new InMemoryCache();
  const second = new InMemoryCache();
  markMyCardgroupsSeeded(first);
  expect(hasSeededMyCardgroups(second)).toBe(false);
  expect(hasSeededMyCardgroups(first)).toBe(true);
});

describe("prependMyCardgroupEdge", () => {
  it("the cold connection selects exactly the fields of MyCardgroupsConnection", () => {
    const cache = new InMemoryCache();
    const node = makeNode("new");

    prependMyCardgroupEdge(cache, node);

    expect(read(cache)).toEqual({
      myCardgroupsConnection: {
        __typename: "CardgroupConnection",
        edges: [{ __typename: "CardgroupEdge", cursor: node.id, node }],
        pageInfo: { __typename: "PageInfo", hasNextPage: false, endCursor: node.id },
        totalCount: 1,
      },
    });
  });

  it("prepends a new edge and bumps totalCount on a warm cache", () => {
    const cache = new InMemoryCache();
    seed(cache, makeConnection(["a", "b"], 5));

    prependMyCardgroupEdge(cache, makeNode("new"));

    const conn = read(cache)?.myCardgroupsConnection;
    expect(conn?.edges.map((e) => e.node.id)).toEqual(["new", "a", "b"]);
    expect(conn?.totalCount).toBe(6);
  });

  it("seeds a fresh connection on a cold cache", () => {
    const cache = new InMemoryCache();

    prependMyCardgroupEdge(cache, makeNode("new"));

    const conn = read(cache)?.myCardgroupsConnection;
    expect(conn?.edges.map((e) => e.node.id)).toEqual(["new"]);
    expect(conn?.totalCount).toBe(1);
  });
});
