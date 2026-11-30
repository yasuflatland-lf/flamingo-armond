import { InMemoryCache } from "@apollo/client";
import { describe, expect, it } from "vitest";
import {
  MyCardgroupsConnectionDocument,
  type MyCardgroupsConnectionQuery,
  type MyCardgroupsConnectionQueryVariables,
} from "@/generated/graphql";
import { prependMyCardgroupEdge, reinsertMyCardgroupEdge, removeMyCardgroupEdge } from "./cache";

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
      hasPreviousPage: false,
      startCursor: ids[0] ? `v1:${ids[0]}` : null,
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

describe("prependMyCardgroupEdge", () => {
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

describe("removeMyCardgroupEdge", () => {
  it("filters the edge, decrements totalCount, and returns the edge and its index", () => {
    const cache = new InMemoryCache();
    seed(cache, makeConnection(["a", "b", "c"], 3));

    const removed = removeMyCardgroupEdge(cache, "b", VARS);
    expect(removed).toEqual({ edge: makeEdge("b"), index: 1 });

    // The live cache has the edge removed and totalCount decremented.
    const conn = read(cache)?.myCardgroupsConnection;
    expect(conn?.edges.map((e) => e.node.id)).toEqual(["a", "c"]);
    expect(conn?.totalCount).toBe(2);
  });

  it("clamps totalCount at 0", () => {
    const cache = new InMemoryCache();
    seed(cache, makeConnection(["a"], 0));

    removeMyCardgroupEdge(cache, "a", VARS);

    expect(read(cache)?.myCardgroupsConnection.totalCount).toBe(0);
  });

  it("does not evict the normalized entity (undo window keeps it live)", () => {
    const cache = new InMemoryCache();
    seed(cache, makeConnection(["a", "b"], 2));

    removeMyCardgroupEdge(cache, "a", VARS);

    // The Cardgroup:a entity is still readable from the normalized cache.
    expect(cache.extract()["Cardgroup:a"]).toBeDefined();
  });

  it("returns null on a cold-cache miss and writes nothing", () => {
    const cache = new InMemoryCache();

    const removed = removeMyCardgroupEdge(cache, "a", VARS);

    expect(removed).toBeNull();
    expect(read(cache)).toBeNull();
  });
});

describe("reinsertMyCardgroupEdge", () => {
  it("restores only the removed edge in the active search connection", () => {
    const cache = new InMemoryCache();
    seed(cache, makeConnection(["a", "b", "c", "d"]));
    const variables = { ...VARS, search: "name" };
    cache.writeQuery({
      query: MyCardgroupsConnectionDocument,
      variables,
      data: { myCardgroupsConnection: makeConnection(["a", "b", "c"]) },
    });

    const removed = removeMyCardgroupEdge(cache, "b", variables);
    removeMyCardgroupEdge(cache, "a", variables);
    if (!removed) throw new Error("Expected the B edge");
    reinsertMyCardgroupEdge(cache, removed, variables);

    const active = cache.readQuery({ query: MyCardgroupsConnectionDocument, variables });
    expect(active?.myCardgroupsConnection).toMatchObject({
      edges: [makeEdge("b"), makeEdge("c")],
      totalCount: 2,
    });
    expect(read(cache)?.myCardgroupsConnection).toEqual(makeConnection(["a", "b", "c", "d"]));
  });
});
