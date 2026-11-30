"use client";

import { useTranslations } from "next-intl";
import { useRef, useState } from "react";
import type { MutationAuthKind } from "@/lib/apollo/errors";
import { formatCardgroupLimit } from "@/lib/cardgroups/quota";
import { type ImportMasterOutcome, useImportMaster } from "./use-import-master";

export type ImportMasterSuccess = Extract<ImportMasterOutcome, { status: "success" }>;

export interface UseImportMasterActionInput {
  /** Runs once per successful import. importingId stays set afterwards (the caller navigates away or marks the deck done). */
  onSuccess: (outcome: ImportMasterSuccess) => void;
  /** Caller-owned guard read at click time: true ignores the click (a seed is in flight, or the deck is already imported). */
  blocked?: boolean;
  /** Caller-namespaced copy for the two screen-specific failures. */
  messages: { notFound: string; rejected: string };
}

export interface ImportMasterAction {
  /** Ignores the call while another import is in flight (useRef mutex) or while blocked. */
  start: (masterId: string) => Promise<void>;
  /** The master being imported; reset to null on every non-success outcome. */
  importingId: string | null;
  /** Banner copy for not_found / limit_reached / rejected. */
  error: string | null;
  /** Sign-in prompt kind for the auth outcome. */
  authError: MutationAuthKind | null;
  clearErrors: () => void;
}

/**
 * Shares import click handling between the catalog detail screen and the onboarding chooser.
 * A useRef mutex prevents two clicks in the same tick from starting duplicate imports.
 */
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
