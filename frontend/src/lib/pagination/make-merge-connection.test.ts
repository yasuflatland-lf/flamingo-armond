import fc from "fast-check";
import { describe, expect, it } from "vitest";
import { makeMergeConnection } from "./make-merge-connection";

interface Edge {
  cursor: string;
  node: { id: string };
}

interface PageInfo {
  hasNextPage: boolean;
  endCursor: string | null;
}

interface Result {
  items: {
    __typename: "ItemConnection";
    edges: Edge[];
    pageInfo: PageInfo;
    totalCount?: number;
  };
}

const edge = (id: string): Edge => ({ cursor: id, node: { id } });

function page(edges: Edge[], pageInfo: PageInfo, totalCount: number): Result {
  return {
    items: { __typename: "ItemConnection", edges, pageInfo, totalCount },
  };
}

describe("makeMergeConnection", () => {
  const merge = makeMergeConnection<Result>("items");

  it("appends only incoming edges with a new node id, keeps prev untouched, takes pageInfo from more and totalCount from prev (property)", () => {
    const id: fc.Arbitrary<string> = fc.constantFrom("a", "b", "c", "d", "e", "f", "g", "h");
    const fields = {
      hasNextPage: fc.boolean(),
      totalCount: fc.nat(50),
    };
    const prevArb = fc.record({ ...fields, ids: fc.uniqueArray(id, { maxLength: 5 }) });
    const moreArb = fc.record({ ...fields, ids: fc.array(id, { maxLength: 8 }) });
    fc.assert(
      fc.property(prevArb, moreArb, (a, b) => {
        const prev = page(
          a.ids.map(edge),
          { hasNextPage: a.hasNextPage, endCursor: a.ids.at(-1) ?? null },
          a.totalCount,
        );
        const more = page(
          b.ids.map((id, index) => ({ ...edge(id), cursor: `more-${index}` })),
          { hasNextPage: b.hasNextPage, endCursor: b.ids.at(-1) ?? null },
          b.totalCount,
        );
        const snapshot = JSON.stringify([prev, more]);
        const merged = merge(prev, more);
        const added = more.items.edges.filter(
          ({ node }, index) => !a.ids.includes(node.id) && b.ids.indexOf(node.id) === index,
        );
        expect(merged.items.edges).toEqual([...prev.items.edges, ...added]);
        const ids = merged.items.edges.map(({ node }) => node.id);
        expect(new Set(ids).size).toBe(ids.length);
        for (const id of b.ids) expect(ids).toContain(id);
        expect(merged.items.pageInfo).toBe(more.items.pageInfo);
        expect(merged.items.totalCount).toBe(prev.items.totalCount);
        expect(merged.items.__typename).toBe("ItemConnection");
        expect(JSON.stringify([prev, more])).toBe(snapshot);
      }),
    );
  });

  it("drops an incoming edge whose node id the list already holds", () => {
    const prev = page([edge("a"), edge("b")], { hasNextPage: true, endCursor: "b" }, 3);
    const more = page([edge("b"), edge("c")], { hasNextPage: false, endCursor: "c" }, 3);
    expect(merge(prev, more).items.edges).toEqual([edge("a"), edge("b"), edge("c")]);
  });

  it("merging the same page twice adds nothing", () => {
    const prev = page([edge("a")], { hasNextPage: true, endCursor: "a" }, 2);
    const more = page([edge("b")], { hasNextPage: false, endCursor: "b" }, 2);
    const once = merge(prev, more);
    expect(merge(once, more)).toEqual(once);
  });

  it("keeps incoming edges that carry no node id", () => {
    const mergeNullable = makeMergeConnection<{
      items: { edges: { cursor: string; node: { id: string } | null }[] };
    }>("items");
    const first = { cursor: "first", node: null };
    const last = { cursor: "last", node: null };
    const prev = { items: { edges: [edge("a")] } };
    const more = { items: { edges: [first, edge("a"), last] } };
    expect(mergeNullable(prev, more).items.edges).toEqual([edge("a"), first, last]);
  });

  it("keeps the first page's totalCount when the next page omits it", () => {
    const prev = page([edge("a")], { hasNextPage: true, endCursor: "a" }, 2);
    const more: Result = {
      items: {
        __typename: "ItemConnection",
        edges: [edge("b")],
        pageInfo: { hasNextPage: false, endCursor: "b" },
      },
    };
    const merged = merge(prev, more);
    expect(merged.items.totalCount).toBe(2);
    expect(merged.items.edges).toEqual([...prev.items.edges, ...more.items.edges]);
    expect(merged.items.pageInfo).toBe(more.items.pageInfo);
  });

  it("carries sibling top-level fields of the incoming result through", () => {
    interface WithSibling extends Result {
      unrelated: string;
    }
    const mergeWithSibling = makeMergeConnection<WithSibling>("items");
    const prev: WithSibling = {
      ...page([edge("a")], { hasNextPage: true, endCursor: "a" }, 2),
      unrelated: "stale",
    };
    const more: WithSibling = {
      ...page([edge("b")], { hasNextPage: false, endCursor: "b" }, 2),
      unrelated: "fresh",
    };

    expect(mergeWithSibling(prev, more).unrelated).toBe("fresh");
  });

  it("returns a fresh reducer per call, so consumers must hold one instance", () => {
    expect(makeMergeConnection<Result>("items")).not.toBe(makeMergeConnection<Result>("items"));
  });
});
