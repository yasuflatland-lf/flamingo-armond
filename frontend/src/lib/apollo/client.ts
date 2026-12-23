"use client";

import { from, HttpLink } from "@apollo/client";
import { ApolloClient, InMemoryCache } from "@apollo/client-integration-nextjs";
import { makeApqLink } from "./apq-link";
import { authLink } from "./auth-link";
import { makeDisplayNameRequiredLink } from "./display-name-required-link";
import { requestIdLink } from "./request-id-link";
import { makeRetryLink } from "./retry-link";

const httpLink = new HttpLink({
  uri: "/api/graphql",
  fetchOptions: { cache: "no-store" },
});

export function makeClient() {
  return new ApolloClient({
    cache: new InMemoryCache({
      typePolicies: {
        UserCardState: { keyFields: false },
      },
    }),
    // Retry must follow requestIdLink to preserve trace IDs and precede authLink to avoid stale auth.
    // It must precede APQ so PersistedQueryNotFound resends share the retry budget.
    // Between retry and auth, the error link sees each authenticated attempt after APQ resolves.
    link: from([
      requestIdLink,
      makeRetryLink(),
      makeDisplayNameRequiredLink(),
      authLink,
      makeApqLink(),
      httpLink,
    ]),
  });
}
