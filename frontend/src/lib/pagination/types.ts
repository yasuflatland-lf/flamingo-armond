/** Input to a parameterised `fetchNextPage` helper used by IntersectionObserver-driven pagination components. */
export interface FetchNextPageInput {
  hasNextPage: boolean;
  endCursor: string | null;
  searchQuery: string | null;
}

/** Infers the edge type from a connection slice. */
export type EdgeOf<TConn> = TConn extends { edges: readonly (infer TEdge)[] } ? TEdge : never;
/** Infers the pageInfo type from a connection slice. */
export type PageInfoOf<TConn> = TConn extends { pageInfo: infer TPageInfo } ? TPageInfo : never;

/** The next-page flag + cursor the shared IO loop reads off `pageInfo`. */
export interface PageInfoLike {
  hasNextPage: boolean;
  endCursor?: string | null;
}

/** The Relay connection slice the shared hook renders and advances. */
export interface ConnectionShape<TEdge, TPageInfo> {
  edges: TEdge[];
  pageInfo: TPageInfo;
  totalCount: number;
}
