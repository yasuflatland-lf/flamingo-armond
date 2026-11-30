import { useApolloClient } from "@apollo/client/react";
import { useCallback, useEffect, useRef } from "react";
import { liftGraphQLCodes } from "@/lib/apollo/graphql-errors";
import { LastViewedCardgroupFieldsFragment, SetLastViewedCardgroupMutation } from "./documents";

/** Fire-and-forget mutation with a typed cache write and redacted warnings. */
export function useSetLastViewedCardgroup(logScope: string): (cardgroupId: string) => void {
  // The mutation is fired via the imperative client API rather than useMutation
  // so the cache update can run regardless of caller render state, and so we
  // can keep the effect's dependency surface narrow.
  //
  // No `optimisticResponse`: setLastViewedCardgroup can return typed errors
  // (InputValidationError, UNAUTHENTICATED) which @apollo/client v3.x does not
  // reliably roll back from optimistic writes — see .claude/rules/pagination.md
  // § "Drop optimisticResponse for mutations that can fail with typed GraphQL errors".
  const client = useApolloClient();

  return useCallback(
    (cardgroupId: string) => {
      void client
        .mutate({
          mutation: SetLastViewedCardgroupMutation,
          variables: { cardgroupId },
          update: (cache, { data }) => {
            // Narrow on __typename before the cache write so an InputValidationError
            // or unknown variant does not silently mutate the cache.
            const payload = data?.setLastViewedCardgroup;
            if (payload?.__typename !== "SetLastViewedCardgroupSuccess") return;
            cache.writeFragment({
              id: cache.identify({
                __typename: "User",
                id: payload.user.id,
              }),
              fragment: LastViewedCardgroupFieldsFragment,
              data: {
                __typename: "User",
                lastViewedCardgroup: payload.user.lastViewedCardgroup,
              },
            });
          },
        })
        .then((result) => {
          const payload = result.data?.setLastViewedCardgroup;
          if (!payload) {
            console.warn(`${logScope} setLastViewedCardgroup returned null payload`);
            return;
          }
          if (payload.__typename !== "SetLastViewedCardgroupSuccess") {
            console.warn(`${logScope} setLastViewedCardgroup non-success variant`, {
              typename: payload.__typename,
            });
          }
        })
        .catch((err) => {
          // err.message is omitted — backend messages may echo user-authored content.
          // See docs/frontend/rsc-error-handling/redact-err-message-from-console-payloads.md.
          console.warn(`${logScope} setLastViewedCardgroup failed`, {
            cardgroupId,
            name: err instanceof Error ? err.name : "unknown",
            codes: liftGraphQLCodes(err),
          });
        });
    },
    [client, logScope],
  );
}

/** Calls the setter once per cardgroupId on mount (StrictMode-safe ref dedupe). */
export function useMarkLastViewedCardgroup(cardgroupId: string, logScope: string): void {
  // Persist this cardgroup as the user's last-viewed cardgroup so the HomePage
  // RSC can land them here on next visit. The sync runs once per mount and is
  // fire-and-forget: the page deliberately does NOT fetch the current
  // last-viewed value (that would put an extra query on the LCP critical path),
  // so the mutation always fires even when the value is already current. The
  // server has no throttle (YAGNI) and the redundant write is harmless. Errors
  // are non-fatal — learning continues.
  //
  // `lastDispatchedRef` is a mutable ref (not state) so it can be read and
  // written synchronously — state updates are async and would allow Strict
  // Mode's double-mount to fire two mutations for the same cardgroupId.
  const setLastViewedCardgroup = useSetLastViewedCardgroup(logScope);
  const lastDispatchedRef = useRef<string | null>(null);
  useEffect(() => {
    if (lastDispatchedRef.current === cardgroupId) return;
    lastDispatchedRef.current = cardgroupId;
    setLastViewedCardgroup(cardgroupId);
  }, [cardgroupId, setLastViewedCardgroup]);
}
