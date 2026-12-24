"use client";

import { useMutation } from "@apollo/client/react";
import { useCallback } from "react";
import { graphql } from "@/generated";
import type { UpdateProfileInput } from "@/generated/graphql";
import { type BackendErrorKind, classifyBackendError } from "@/lib/apollo/errors";
import { liftGraphQLCodes } from "@/lib/apollo/graphql-errors";
import type { UnexpectedPayload, ValidationFailure } from "@/lib/apollo/mutation-outcome";

const UpdateProfileMutation = graphql(`
  mutation UpdateProfile($input: UpdateProfileInput!) {
    updateProfile(input: $input) {
      __typename
      ... on UpdateProfileSuccess {
        user {
          id
          displayName
          bio
          avatarUrl
        }
      }
      ... on InputValidationError {
        field
        message
      }
    }
  }
`);

type UpdateProfileOutcome =
  | { status: "success" }
  | ValidationFailure
  | { status: "unauthenticated" }
  | UnexpectedPayload
  | { status: "rejected"; kind: BackendErrorKind };

export function useUpdateProfile() {
  const [updateProfile, { loading, reset }] = useMutation(UpdateProfileMutation);

  const submit = useCallback(
    async (input: UpdateProfileInput): Promise<UpdateProfileOutcome> => {
      try {
        const result = await updateProfile({ variables: { input } });
        const payload = result.data?.updateProfile;
        // TypeScript narrows the payload to `never` after all known variants are handled.
        const typename = payload?.__typename ?? null;
        if (payload?.__typename === "InputValidationError") {
          return { status: "validation", field: payload.field, message: payload.message };
        }
        if (payload?.__typename === "UpdateProfileSuccess") {
          return { status: "success" };
        }
        console.warn("[useUpdateProfile] unexpected updateProfile payload", { typename });
        return { status: "unexpected" };
      } catch (err) {
        const codes = liftGraphQLCodes(err);
        const kind = classifyBackendError(err) ?? "other";
        if (kind === "unauthenticated") return { status: "unauthenticated" };
        // Backend error messages may echo user input.
        console.warn("[useUpdateProfile] updateProfile rejected", {
          name: err instanceof Error ? err.name : "unknown",
          codes,
        });
        return { status: "rejected", kind };
      }
    },
    [updateProfile],
  );

  return { submit, loading, reset };
}
