"use client";

import { useTranslations } from "next-intl";
import { useRef, useState } from "react";
import type { MutationAuthKind } from "@/lib/apollo/errors";
import { formatCardgroupLimit } from "@/lib/cardgroups/quota";
import { type ImportMasterOutcome, useImportMaster } from "./use-import-master";

export type ImportMasterSuccess = Extract<ImportMasterOutcome, { status: "success" }>;

export interface UseImportMasterActionInput {
  onSuccess: (outcome: ImportMasterSuccess) => void;
  blocked?: boolean;
  messages: { notFound: string; rejected: string };
}

export interface ImportMasterAction {
  start: (masterId: string) => Promise<void>;
  /** Stays set after success while the caller shows completion or navigates away. */
  importingId: string | null;
  error: string | null;
  authError: MutationAuthKind | null;
  clearErrors: () => void;
}

export function useImportMasterAction({
  onSuccess,
  blocked,
  messages,
}: UseImportMasterActionInput): ImportMasterAction {
  const t = useTranslations("Cardgroups");
  const { importMasterCardgroup } = useImportMaster();
  const inFlight = useRef<boolean>(false);
  const [importingId, setImportingId] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [authError, setAuthError] = useState<MutationAuthKind | null>(null);

  function clearErrors() {
    setError(null);
    setAuthError(null);
  }

  async function start(masterId: string) {
    if (blocked || inFlight.current) return;
    inFlight.current = true;
    clearErrors();
    setImportingId(masterId);

    const outcome = await importMasterCardgroup(masterId);
    switch (outcome.status) {
      case "success":
        onSuccess(outcome);
        return;
      case "auth":
        setAuthError(outcome.kind);
        break;
      case "not_found":
        setError(messages.notFound);
        break;
      case "limit_reached":
        setError(formatCardgroupLimit(t, outcome));
        break;
      case "rejected":
        setError(messages.rejected);
        break;
    }
    inFlight.current = false;
    setImportingId(null);
  }

  return { start, importingId, error, authError, clearErrors };
}
