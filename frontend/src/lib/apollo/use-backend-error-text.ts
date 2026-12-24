"use client";

import { useTranslations } from "next-intl";
import { useCallback } from "react";
import { type BackendErrorKind, classifyBackendError } from "./errors";

export function useBackendErrorText() {
  const t = useTranslations("Errors");
  // "other" returns `fallback`; every other kind returns its `Errors` message.
  const textOf = useCallback(
    (kind: BackendErrorKind, fallback: string) => (kind === "other" ? fallback : t(kind)),
    [t],
  );
  // undefined when classifyBackendError returns null.
  const bannerOf = useCallback(
    (err: unknown, fallback: string, knownFields?: readonly string[]) => {
      const kind = classifyBackendError(err, knownFields);
      return kind === null ? undefined : textOf(kind, fallback);
    },
    [textOf],
  );
  return { textOf, bannerOf };
}
