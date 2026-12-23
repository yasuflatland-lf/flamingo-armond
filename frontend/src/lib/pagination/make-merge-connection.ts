interface EdgesSlice {
  edges: readonly { node?: { id?: unknown } | null }[];
  totalCount?: number;
}

export function makeMergeConnection<TData>(
  connectionField: keyof TData,
): (prev: TData, more: TData) => TData {
  return (prev, more) => {
    const prevConn = prev[connectionField] as EdgesSlice;
    const moreConn = more[connectionField] as EdgesSlice;
    const edges = [...prevConn.edges];
    const seen = new Set<string>();
    for (const edge of edges) {
      const id = edge?.node?.id;
      if (typeof id === "string") seen.add(id);
    }
    for (const edge of moreConn.edges) {
      const id = edge?.node?.id;
      if (typeof id === "string") {
        if (seen.has(id)) continue;
        seen.add(id);
      }
      edges.push(edge);
    }
    return {
      ...more,
      [connectionField]: {
        ...moreConn,
        edges,
        totalCount: prevConn.totalCount,
      },
    } as TData;
  };
}
