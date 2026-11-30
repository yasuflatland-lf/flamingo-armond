"use client";

import type { ErrorLike, TypedDocumentNode } from "@apollo/client";
import { useLazyQuery } from "@apollo/client/react";
import { useCallback, useEffect } from "react";
import { liftGraphQLCodes } from "@/lib/apollo/graphql-errors";
import { useSheetTargetLoading } from "./use-sheet-target-loading";

export interface UseSheetEditTargetInput<TData, TTarget> {
  /** The open sheet's `?edit=<id>`, or null when no edit sheet is open. */
  editId: string | null;
  document: TypedDocumentNode<TData, { id: string }>;
  fetchPolicy: "network-only" | "no-cache";
  /** Picks the possibly fragment-masked target node out of the query result. */
  select: (data: TData) => TTarget | null | undefined;
  /** Log prefix for rejected loads, such as `[admin/roles]`. */
  logScope: string;
}

export interface SheetEditTarget<TTarget> {
  /** The selected target when the query's variables match the open sheet id. */
  target: TTarget | null;
  /** Whether the open sheet is waiting for its target. */
  loading: boolean;
  error: ErrorLike | undefined;
  /** Loads the current edit id again when an edit sheet is open. */
  reload: () => void;
}

export function useSheetEditTarget<TData, TTarget>({
  editId,
  document,
  fetchPolicy,
  select,
  logScope,
}: UseSheetEditTargetInput<TData, TTarget>): SheetEditTarget<TTarget> {
  const [load, query] = useLazyQuery(document, {
    fetchPolicy,
    notifyOnNetworkStatusChange: true,
  });
  const { matchesSheet, loading } = useSheetTargetLoading(editId, query);

  const reload = useCallback(() => {
    if (editId === null) return;
    void load({ variables: { id: editId } }).catch((err: unknown) => {
      console.warn(`${logScope} load edit target rejected`, {
        id: editId,
        name: err instanceof Error ? err.name : "unknown",
        codes: liftGraphQLCodes(err),
      });
    });
  }, [editId, load, logScope]);

  useEffect(() => {
    reload();
  }, [reload]);

  return {
    target: matchesSheet && query.data !== undefined ? (select(query.data) ?? null) : null,
    loading: editId !== null && loading,
    error: matchesSheet ? query.error : undefined,
    reload,
  };
}
