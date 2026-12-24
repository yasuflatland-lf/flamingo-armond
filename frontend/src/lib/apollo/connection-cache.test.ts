import { InMemoryCache } from "@apollo/client";
import fc from "fast-check";
import { describe, expect, it, vi } from "vitest";
import {
  CardsByCardgroupConnectionDocument,
  type CardsByCardgroupConnectionQuery,
  type CardsByCardgroupConnectionQueryVariables,
} from "@/generated/graphql";
import {
  prependConnectionEdge,
  reinsertConnectionEdge,
  reinsertConnectionEdgeAcrossVariants,
  removeConnectionEdgeAcrossVariants,
  removeConnectionEdges,
  takeConnectionEdge,
  takeConnectionEdgeAcrossVariants,
} from "./connection-cache";

const CARDGROUP_ID = "cg-1";

const VARS: CardsByCardgroupConnectionQueryVariables = {
  cardgroupId: CARDGROUP_ID,
  first: 20,
  search: null,
};

const FILTERED_VARS: CardsByCardgroupConnectionQueryVariables = {
  cardgroupId: CARDGROUP_ID,
  first: 20,
  search: "a",
};

const POOL = ["a", "b", "c", "d", "e", "f", "g", "h"] as const;
const idsArb = fc.uniqueArray(fc.constantFrom(...POOL));

type CardNode =
  CardsByCardgroupConnectionQuery["cardsByCardgroupConnection"]["edges"][number]["node"];

function makeNode(id: string): CardNode {
  return {
    __typename: "Card",
    id,
    front: `front-${id}`,
    back: `back-${id}`,
    cardgroupId: CARDGROUP_ID,
  };
}

function makeEdge(id: string) {
  return { __typename: "CardEdge" as const, cursor: `cursor:${id}`, node: makeNode(id) };
}

function makeConnection(
  ids: string[],
  totalCount = ids.length,
): CardsByCardgroupConnectionQuery["cardsByCardgroupConnection"] {
  return {
    __typename: "CardConnection",
    edges: ids.map(makeEdge),
    pageInfo: {
      __typename: "PageInfo",
      hasNextPage: false,
      endCursor: ids.at(-1) ?? null,
    },
    totalCount,
  };
}

function seed(
  cache: InMemoryCache,
  connection: CardsByCardgroupConnectionQuery["cardsByCardgroupConnection"],
  variables = VARS,
) {
  cache.writeQuery({
    query: CardsByCardgroupConnectionDocument,
    variables,
    data: { cardsByCardgroupConnection: connection },
  });
}

function read(cache: InMemoryCache, variables = VARS) {
  return cache.readQuery({ query: CardsByCardgroupConnectionDocument, variables });
}

const buildColdConnection = () => makeConnection(["cold"], 1);

const connectionInput = {
  document: CardsByCardgroupConnectionDocument,
  variables: VARS,
  connectionField: "cardsByCardgroupConnection",
} as const;

describe("per-row connection rollback", () => {
  it("takeConnectionEdge returns the edge and its index and decrements totalCount", () => {
    const cache = new InMemoryCache();
    seed(cache, makeConnection(["A", "B", "C"], 5));

    expect(takeConnectionEdge(cache, { ...connectionInput, id: "B" })).toEqual({
      edge: makeEdge("B"),
      index: 1,
    });
    expect(read(cache)?.cardsByCardgroupConnection).toMatchObject({
      edges: [makeEdge("A"), makeEdge("C")],
      totalCount: 4,
    });
    expect(cache.extract()["Card:B"]).toBeDefined();
  });

  it("takeConnectionEdge returns null and writes nothing on a cold cache or a missing id", () => {
    const cache = new InMemoryCache();
    const write = vi.spyOn(cache, "writeQuery");
    expect(takeConnectionEdge(cache, { ...connectionInput, id: "A" })).toBeNull();
    expect(write).not.toHaveBeenCalled();

    seed(cache, makeConnection(["A"]));
    write.mockClear();
    expect(takeConnectionEdge(cache, { ...connectionInput, id: "cursor:A" })).toBeNull();
    expect(write).not.toHaveBeenCalled();
  });

  it("reinsertConnectionEdge puts the edge back at its original index (clamped to length)", () => {
    const cache = new InMemoryCache();
    const removed = { edge: makeEdge("B"), index: 1 };
    seed(cache, makeConnection(["A", "C"], 4));
    reinsertConnectionEdge(cache, { ...connectionInput, removed });
    expect(read(cache)?.cardsByCardgroupConnection).toMatchObject({
      edges: [makeEdge("A"), makeEdge("B"), makeEdge("C")],
      totalCount: 5,
    });

    seed(cache, makeConnection([]));
    reinsertConnectionEdge(cache, { ...connectionInput, removed });
    expect(read(cache)?.cardsByCardgroupConnection).toMatchObject({
      edges: [makeEdge("B")],
      totalCount: 1,
    });
  });

  it("reinsertConnectionEdge is a no-op when the node is already present", () => {
    const cache = new InMemoryCache();
    const removed = { edge: { ...makeEdge("A"), cursor: "old-cursor" }, index: 0 };
    seed(cache, makeConnection(["A"]));
    const write = vi.spyOn(cache, "writeQuery");

    reinsertConnectionEdge(cache, { ...connectionInput, removed });

    expect(write).not.toHaveBeenCalled();
  });

  it("reinsertConnectionEdge writes nothing on a cold cache", () => {
    const cache = new InMemoryCache();
    const write = vi.spyOn(cache, "writeQuery");
    reinsertConnectionEdge(cache, {
      ...connectionInput,
      removed: { edge: makeEdge("A"), index: 0 },
    });
    expect(write).not.toHaveBeenCalled();
  });

  it("restores a removed row below a row prepended during the undo window", () => {
    const cache = new InMemoryCache();
    seed(cache, makeConnection(["F", "C"]));

    const removed = takeConnectionEdge(cache, { ...connectionInput, id: "F" });
    takeConnectionEdge(cache, { ...connectionInput, id: "C" });
    prependConnectionEdge(cache, {
      ...connectionInput,
      edgeTypename: "CardEdge",
      node: makeNode("N"),
    });
    if (!removed) throw new Error("Expected F to be removed");
    reinsertConnectionEdge(cache, { ...connectionInput, removed });

    const connection = read(cache)?.cardsByCardgroupConnection;
    expect(connection?.edges.map((edge) => edge.node.id)).toEqual(["N", "F"]);
    expect(connection?.totalCount).toBe(2);
  });

  it.each([
    { name: "single query", acrossVariants: false },
    { name: "across variants", acrossVariants: true },
  ])(
    "matches the server in original order when all takes have settled ($name)",
    ({ acrossVariants }) => {
      const ids = ["A", "B", "C"] as const;
      const kinds = ["take", "reinsert", "commit", "prepend"];
      const operation = fc.record({
        id: fc.constantFrom(...ids),
        kind: fc.constantFrom(...kinds),
      });

      fc.assert(
        fc.property(
          fc.shuffledSubarray([...ids], { minLength: ids.length, maxLength: ids.length }),
          fc.array(operation),
          fc.tuple(fc.boolean(), fc.boolean(), fc.boolean()),
          (original, operations, commitRemaining) => {
            const cache = new InMemoryCache();
            seed(cache, makeConnection(original));
            const filteredVars = { ...VARS, search: "filtered" };
            if (acrossVariants) seed(cache, makeConnection([...original].reverse()), filteredVars);
            const server = new Set<string>(original);
            const expectedOrder: string[] = [...original];
            const pending = new Map<(typeof ids)[number], () => void>();
            let newRowCount = 0;

            function assertQuiescent() {
              const expected = expectedOrder.filter((id) => server.has(id));
              const connection = read(cache)?.cardsByCardgroupConnection;
              expect(connection?.edges.map((edge) => edge.node.id)).toEqual(expected);
              expect(connection?.totalCount).toBe(expected.length);
              if (acrossVariants) {
                const filtered = read(cache, filteredVars)?.cardsByCardgroupConnection;
                const filteredExpected = expected.filter((id) => !id.startsWith("new-")).reverse();
                expect(filtered?.edges.map((edge) => edge.node.id)).toEqual(filteredExpected);
                expect(filtered?.totalCount).toBe(filteredExpected.length);
              }
            }

            for (const { id, kind } of operations) {
              const undo = pending.get(id);
              if (kind === "prepend") {
                const newId = `new-${newRowCount++}`;
                prependConnectionEdge(cache, {
                  ...connectionInput,
                  edgeTypename: "CardEdge",
                  node: makeNode(newId),
                });
                expectedOrder.unshift(newId);
                server.add(newId);
              } else if (kind === "take") {
                if (acrossVariants) {
                  const target = { connectionField: connectionInput.connectionField, id };
                  const removed = takeConnectionEdgeAcrossVariants(cache, target);
                  if (removed.length > 0) {
                    pending.set(id, () =>
                      reinsertConnectionEdgeAcrossVariants(cache, { ...target, removed }),
                    );
                  }
                } else {
                  const removed = takeConnectionEdge(cache, { ...connectionInput, id });
                  if (removed) {
                    pending.set(id, () =>
                      reinsertConnectionEdge(cache, { ...connectionInput, removed }),
                    );
                  }
                }
              } else if (undo) {
                if (kind === "commit") server.delete(id);
                else undo();
                pending.delete(id);
              }
              if (pending.size === 0) assertQuiescent();
            }

            for (const [id, undo] of pending) {
              if (commitRemaining[ids.indexOf(id)]) server.delete(id);
              else undo();
            }
            assertQuiescent();
          },
        ),
      );
    },
  );
});

describe("prependConnectionEdge", () => {
  it("no-ops on a cold cache when buildColdConnection is omitted", () => {
    const cache = new InMemoryCache();

    prependConnectionEdge(cache, {
      document: CardsByCardgroupConnectionDocument,
      variables: VARS,
      connectionField: "cardsByCardgroupConnection",
      edgeTypename: "CardEdge",
      node: makeNode("new"),
    });

    expect(read(cache)).toBeNull();
  });

  it("seeds a fresh connection on a cold cache when buildColdConnection is provided", () => {
    const cache = new InMemoryCache();

    prependConnectionEdge(cache, {
      document: CardsByCardgroupConnectionDocument,
      variables: VARS,
      connectionField: "cardsByCardgroupConnection",
      edgeTypename: "CardEdge",
      node: makeNode("cold"),
      buildColdConnection,
    });

    const result = read(cache);
    expect(result?.cardsByCardgroupConnection.edges.map((e) => e.node.id)).toEqual(["cold"]);
    expect(result?.cardsByCardgroupConnection.totalCount).toBe(1);
  });

  it("prepends an unseen node and bumps totalCount, and leaves the connection unchanged for a node already present (property)", () => {
    fc.assert(
      fc.property(
        idsArb,
        fc.nat(10),
        fc.constantFrom(...POOL, "new"),
        (ids: string[], total, newId) => {
          const cache = new InMemoryCache();
          seed(cache, makeConnection(ids, total));
          prependConnectionEdge(cache, {
            ...connectionInput,
            edgeTypename: "CardEdge",
            node: makeNode(newId),
          });

          const result = read(cache)?.cardsByCardgroupConnection;
          const present = ids.includes(newId);
          expect(result?.edges.map((edge) => edge.node.id)).toEqual(
            present ? ids : [newId, ...ids],
          );
          expect(result?.totalCount).toBe(present ? total : total + 1);
        },
      ),
    );
  });
});

describe("removeConnectionEdges", () => {
  it("keeps the remaining edges in order, clamps totalCount at 0 and evicts every listed entity, warm or cold (property)", () => {
    fc.assert(
      fc.property(
        idsArb,
        fc.nat(10),
        fc.subarray([...POOL]),
        fc.nat(12),
        fc.boolean(),
        (ids, total, removeIds, deletedCount, warm) => {
          const cache = new InMemoryCache();
          seed(cache, makeConnection(ids, total), warm ? VARS : FILTERED_VARS);
          removeConnectionEdges(cache, {
            ...connectionInput,
            entityTypename: "Card",
            ids: removeIds,
            deletedCount,
          });

          const result = read(cache);
          if (warm) {
            const connection = result?.cardsByCardgroupConnection;
            expect(connection?.edges.map((edge) => edge.node.id)).toEqual(
              ids.filter((id) => !removeIds.includes(id)),
            );
            expect(connection?.totalCount).toBe(Math.max(0, total - deletedCount));
          } else {
            expect(result).toBeNull();
          }
          const entities = cache.extract();
          for (const id of removeIds) {
            expect(entities[`Card:${id}`]).toBeUndefined();
          }
        },
      ),
    );
  });

  it("evicts the normalized entities and runs gc", () => {
    const cache = new InMemoryCache();
    seed(cache, makeConnection(["a", "b"], 2));
    const evictSpy = vi.spyOn(cache, "evict");
    const gcSpy = vi.spyOn(cache, "gc");

    removeConnectionEdges(cache, {
      document: CardsByCardgroupConnectionDocument,
      variables: VARS,
      connectionField: "cardsByCardgroupConnection",
      entityTypename: "Card",
      ids: ["a"],
      deletedCount: 1,
    });

    expect(evictSpy).toHaveBeenCalledWith({ id: "Card:a" });
    expect(gcSpy).toHaveBeenCalledTimes(1);
    expect(cache.extract()["Card:a"]).toBeUndefined();
  });
});

describe("connection deletes across variants", () => {
  function seedVariant(
    cache: InMemoryCache,
    variables: CardsByCardgroupConnectionQueryVariables,
    ids: string[],
    totalCount = ids.length,
  ) {
    cache.writeQuery({
      query: CardsByCardgroupConnectionDocument,
      variables,
      data: { cardsByCardgroupConnection: makeConnection(ids, totalCount) },
    });
  }

  function readVariant(cache: InMemoryCache, variables: CardsByCardgroupConnectionQueryVariables) {
    return cache.readQuery({ query: CardsByCardgroupConnectionDocument, variables });
  }

  it("keeps the original order when overlapping variant removals are undone in order", () => {
    const cache = new InMemoryCache();
    seedVariant(cache, VARS, ["C", "B", "D"]);
    seedVariant(cache, FILTERED_VARS, ["B", "D", "C"]);
    const first = { connectionField: connectionInput.connectionField, id: "C" };
    const second = { connectionField: connectionInput.connectionField, id: "D" };

    const removedFirst = takeConnectionEdgeAcrossVariants(cache, first);
    const removedSecond = takeConnectionEdgeAcrossVariants(cache, second);
    reinsertConnectionEdgeAcrossVariants(cache, { ...first, removed: removedFirst });
    reinsertConnectionEdgeAcrossVariants(cache, { ...second, removed: removedSecond });

    const unfiltered = readVariant(cache, VARS)?.cardsByCardgroupConnection;
    expect(unfiltered?.edges.map((edge) => edge.node.id)).toEqual(["C", "B", "D"]);
    expect(unfiltered?.totalCount).toBe(3);
    const filtered = readVariant(cache, FILTERED_VARS)?.cardsByCardgroupConnection;
    expect(filtered?.edges.map((edge) => edge.node.id)).toEqual(["B", "D", "C"]);
    expect(filtered?.totalCount).toBe(3);
  });

  it("reinsert clamps the index and preserves variants that already contain the row", () => {
    const cache = new InMemoryCache();
    const target = { connectionField: "cardsByCardgroupConnection", id: "c" };
    seedVariant(cache, VARS, ["a", "b", "c"], 0);
    seedVariant(cache, FILTERED_VARS, ["c", "a"]);

    const removed = takeConnectionEdgeAcrossVariants(cache, target);
    expect(removed).toHaveLength(2);
    expect(readVariant(cache, VARS)?.cardsByCardgroupConnection.totalCount).toBe(0);
    expect(cache.extract()["Card:c"]).toBeDefined();

    seedVariant(cache, VARS, ["d"]);
    seedVariant(cache, FILTERED_VARS, ["a", "c"], 3);
    const alreadyRestored = readVariant(cache, FILTERED_VARS);
    reinsertConnectionEdgeAcrossVariants(cache, { ...target, removed });

    expect(readVariant(cache, VARS)?.cardsByCardgroupConnection).toMatchObject({
      edges: [makeEdge("d"), makeEdge("c")],
      totalCount: 2,
    });
    expect(readVariant(cache, FILTERED_VARS)).toEqual(alreadyRestored);
  });

  it("removes the id from exactly the variants that contain it and lowers each totalCount by one, never below 0 (property)", () => {
    fc.assert(
      fc.property(
        idsArb,
        idsArb,
        fc.nat(10),
        fc.nat(10),
        fc.constantFrom(...POOL),
        (allIds, filteredIds, allTotal, filteredTotal, id) => {
          const cache = new InMemoryCache();
          seedVariant(cache, VARS, allIds, allTotal);
          seedVariant(cache, FILTERED_VARS, filteredIds, filteredTotal);
          removeConnectionEdgeAcrossVariants(cache, {
            connectionField: connectionInput.connectionField,
            entityTypename: "Card",
            id,
          });

          for (const [variables, ids, total] of [
            [VARS, allIds, allTotal],
            [FILTERED_VARS, filteredIds, filteredTotal],
          ] as const) {
            const result = readVariant(cache, variables)?.cardsByCardgroupConnection;
            expect(result?.edges.map((edge) => edge.node.id)).toEqual(
              ids.filter((other) => other !== id),
            );
            expect(result?.totalCount).toBe(ids.includes(id) ? Math.max(0, total - 1) : total);
          }
          expect(cache.extract()[`Card:${id}`]).toBeUndefined();
        },
      ),
    );
  });

  it("evicts the normalized entity and runs gc", () => {
    const cache = new InMemoryCache();
    seedVariant(cache, VARS, ["a", "b"], 2);
    const evictSpy = vi.spyOn(cache, "evict");
    const gcSpy = vi.spyOn(cache, "gc");

    removeConnectionEdgeAcrossVariants(cache, {
      connectionField: "cardsByCardgroupConnection",
      entityTypename: "Card",
      id: "a",
    });

    expect(evictSpy).toHaveBeenCalledWith({ id: "Card:a" });
    expect(gcSpy).toHaveBeenCalledTimes(1);
    expect(cache.extract()["Card:a"]).toBeUndefined();
  });
});
