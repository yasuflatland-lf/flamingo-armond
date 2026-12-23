"use client";

import { ErrorLink } from "@apollo/client/link/error";
import { DISPLAY_NAME_REQUIRED_CODE, liftGraphQLCodes, ONBOARDING_PATH } from "./graphql-errors";

export function makeDisplayNameRequiredLink(
  navigate: (path: string) => void = (path) => window.location.assign(path),
): ErrorLink {
  return new ErrorLink(({ error }) => {
    if (
      liftGraphQLCodes(error).includes(DISPLAY_NAME_REQUIRED_CODE) &&
      !window.location.pathname.startsWith(ONBOARDING_PATH)
    ) {
      navigate(ONBOARDING_PATH);
    }
  });
}
