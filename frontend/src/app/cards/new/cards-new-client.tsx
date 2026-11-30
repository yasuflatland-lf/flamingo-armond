"use client";

import { useMutation } from "@apollo/client/react";
import { useRouter, useSearchParams } from "next/navigation";
import { useTranslations } from "next-intl";
import { useState } from "react";
import { CreateCardMutation, UpdateCardMutation } from "@/app/cardgroups/queries";
import { SetLastViewedCardgroupMutation } from "@/app/learn/queries";
import { CardForm } from "@/components/cardgroups/card-form";
import { CardgroupChip } from "@/components/cardgroups/cardgroup-chip";
import CardgroupPickerSheet from "@/components/cardgroups/cardgroup-picker-sheet";
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@/components/ui/alert-dialog";
import { buttonVariants } from "@/components/ui/button";
import { ErrorBanner } from "@/components/ui/error-banner";
import { getBackendErrorBanner, getBackendFieldErrors } from "@/lib/apollo/errors";
import { liftGraphQLCodes } from "@/lib/apollo/graphql-errors";
import { sanitizeReturnTo } from "@/lib/sanitize-return-to";

type Cardgroup = {
  id: string;
  name: string;
};

type Props = {
  /** Server-resolved cardgroup id (may be null when no cardgroup is pre-selected). */
  initialCardgroupId: string | null;
  /** When true the picker opens immediately on mount (no pre-selected cardgroup). */
  forcePickerOpen: boolean;
  /** Cardgroups owned by the current user, seeded server-side. */
  myCardgroups: Cardgroup[];
};

/**
 * Holds the duplicate-card payload returned by the backend plus the user's
 * attempted submission, so the overwrite-confirm dialog can render a
 * side-by-side comparison without re-reading from form state.
 */
type DuplicateState = {
  existingCardId: string;
  existingBack: string;
  attemptedFront: string;
  attemptedBack: string;
} | null;

function DuplicateOverwriteDialog({
  duplicate,
  onConfirm,
  onCancel,
  loading,
  error,
}: {
  duplicate: NonNullable<DuplicateState>;
  onConfirm: () => void;
  onCancel: () => void;
  loading: boolean;
  error: string | null;
}) {
  const t = useTranslations("Cards");
  const tCommon = useTranslations("Common");

  return (
    <AlertDialog
      open
      onOpenChange={(open) => {
        // Radix calls onOpenChange(false) for Escape, outside-click and (by
        // default) for Action/Cancel button clicks. We suppress the Action
        // auto-close via event.preventDefault() in onConfirm so the dialog
        // can stay open if the overwrite mutation fails; everything else
        // (Escape, outside-click, the Cancel button) routes to onCancel.
        if (!open) onCancel();
      }}
    >
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>{t("duplicateTitle")}</AlertDialogTitle>
          <AlertDialogDescription>
            {t("duplicateDesc", { front: duplicate.attemptedFront })}
          </AlertDialogDescription>
        </AlertDialogHeader>

        <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
          <div className="space-y-1">
            <div className="text-xs font-medium text-muted-foreground">{t("existingBack")}</div>
            <pre className="whitespace-pre-wrap break-words rounded-md border bg-muted/40 p-2 text-sm">
              {duplicate.existingBack}
            </pre>
          </div>
          <div className="space-y-1">
            <div className="text-xs font-medium text-muted-foreground">{t("newBack")}</div>
            <pre className="whitespace-pre-wrap break-words rounded-md border bg-muted/40 p-2 text-sm">
              {duplicate.attemptedBack}
            </pre>
          </div>
        </div>

        {error ? <ErrorBanner>{error}</ErrorBanner> : null}

        <AlertDialogFooter>
          <AlertDialogCancel disabled={loading}>{tCommon("cancel")}</AlertDialogCancel>
          <AlertDialogAction
            className={buttonVariants({ variant: "destructive" })}
            onClick={(e) => {
              // Suppress Radix's default close-on-action behaviour. Closing is
              // driven by the parent clearing `duplicate` after a successful
              // overwrite; on failure the dialog must stay mounted so the user
              // can retry or cancel.
              e.preventDefault();
              onConfirm();
            }}
            disabled={loading}
          >
            {loading ? t("overwriting") : t("overwrite")}
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  );
}

export default function CardsNewClient({
  initialCardgroupId,
  forcePickerOpen,
  myCardgroups,
}: Props) {
  const t = useTranslations("Cards");
  const router = useRouter();
  const searchParams = useSearchParams();
  const [pickerOpen, setPickerOpen] = useState(forcePickerOpen);

  // URL is the single source of truth; fall back to server-resolved id.
  const urlCardgroupId = searchParams.get("cardgroup");
  const currentId = urlCardgroupId ?? initialCardgroupId;

  // Sanitize the ?return= param so an open-redirect cannot be introduced via
  // user-supplied input. sanitizeReturnTo rejects external URLs (protocol-
  // relative or scheme-bearing) and returns null for anything that is not a
  // safe internal path. The type is string | null (required, not optional) so
  // downstream branches must acknowledge the absence explicitly.
  const returnTo: string | null = sanitizeReturnTo(searchParams.get("return") ?? undefined);

  const currentName =
    currentId != null ? (myCardgroups.find((cg) => cg.id === currentId)?.name ?? null) : null;

  const [createCard, { loading: creating, error: createError }] = useMutation(CreateCardMutation);
  const [createUnexpected, setCreateUnexpected] = useState(false);
  // Do not carry an `optimisticResponse` for either mutation. setLastViewed can
  // fail typed (BAD_USER_INPUT when the cardgroup was deleted between page render
  // and submit) and Apollo v3.x does not roll back optimistic writes on typed
  // errors — see docs/pagination/drop-optimistic-response-typed-errors.md.
  const [setLastViewed] = useMutation(SetLastViewedCardgroupMutation);
  // Same Apollo v3.x rollback caveat as createCard above (UNAUTHENTICATED on
  // session expiry, BAD_USER_INPUT from validators).
  const [updateCard, { loading: overwriting }] = useMutation(UpdateCardMutation);

  const [duplicate, setDuplicate] = useState<DuplicateState>(null);
  // Inline error rendered inside DuplicateOverwriteDialog when updateCard fails.
  // Sibling state (rather than reusing createError) so the dialog stays open
  // and the message survives even after the create-mutation hook resets.
  const [overwriteError, setOverwriteError] = useState<string | null>(null);

  // Shared post-success tail for both the create and overwrite paths:
  // fire-and-forget the last-viewed hint (must not block the UI; setLastViewed
  // can fail typed when the cardgroup was deleted between page render and
  // submit), then navigate away. When a ?return= param was supplied (and
  // passed the open-redirect guard above), push to that path; otherwise push
  // to the cardgroup's cards list. See docs/pagination/drop-optimistic-response-typed-errors.md.
  function finishCreationAndNavigate() {
    if (!currentId) return;
    void setLastViewed({ variables: { cardgroupId: currentId } }).catch((err) => {
      // err.message is omitted — backend messages may echo user-authored content.
      // See docs/frontend/rsc-error-handling/redact-err-message-from-console-payloads.md.
      console.warn("[cards-new] setLastViewedCardgroup failed", {
        cardgroupId: currentId,
        name: err instanceof Error ? err.name : "unknown",
        codes: liftGraphQLCodes(err),
      });
    });
    router.push(returnTo ?? `/cardgroups/${currentId}/cards`);
  }

  async function handleCreate(values: { front: string; back: string }) {
    setCreateUnexpected(false);
    if (!currentId) return;
    try {
      const result = await createCard({
        variables: {
          input: { cardgroupId: currentId, front: values.front, back: values.back },
        },
      });
      // createCard returns a union: branch on __typename for routine validation
      // (CardDuplicateFrontError) rather than catching a thrown gqlerror — thrown
      // errors are reserved for real failures (auth, network, internal).
      const payload = result.data?.createCard;
      const typename = payload?.__typename ?? null;
      if (payload?.__typename === "CreateCardSuccess") {
        finishCreationAndNavigate();
        return;
      }
      if (payload?.__typename === "CardDuplicateFrontError") {
        setDuplicate({
          existingCardId: payload.existingCardId,
          existingBack: payload.existingBack,
          attemptedFront: values.front,
          attemptedBack: values.back,
        });
        return;
      }
      console.warn("[cards-new-client] unexpected createCard payload", {
        typename,
        cardgroupId: currentId,
      });
      setCreateUnexpected(true);
    } catch (err) {
      console.error("[cards-new-client] create card rejection", {
        name: err instanceof Error ? err.name : "unknown",
        cardgroupId: currentId,
      });
    }
  }

  async function handleOverwrite() {
    if (!duplicate || !currentId) return;
    setOverwriteError(null);

    const result = await updateCard({
      variables: {
        id: duplicate.existingCardId,
        input: { back: duplicate.attemptedBack },
      },
    }).catch((err) => {
      // Network, auth, or field-level validation rejection (GraphQL error channel).
      // Field-level error on `back` is the only validation-failure shape updateCard
      // can return on this path (the input only carries `back`); surface it directly
      // since getBackendErrorBanner skips field-level BAD_USER_INPUT.
      const fieldErrors = getBackendFieldErrors(err);
      const banner = getBackendErrorBanner(err);
      const message = fieldErrors.back ?? banner ?? t("overwriteFailed");
      setOverwriteError(message);
      console.error("[cards-new-client] overwrite card rejection", {
        name: err instanceof Error ? err.name : "unknown",
        cardgroupId: currentId,
        cardId: duplicate.existingCardId,
      });
      return null;
    });

    if (!result) return;

    const payload = result.data?.updateCard;

    if (payload?.__typename === "InputValidationError") {
      // Field-level error on `back` is the only validation-failure shape updateCard
      // can return on this path (the input only carries `back`); surface the
      // backend message directly so the user can correct the value.
      setOverwriteError(payload.message);
      return;
    }

    if (payload?.__typename === "UpdateCardSuccess") {
      setDuplicate(null);
      finishCreationAndNavigate();
      return;
    }

    // Unknown variant: null payload or a future union variant the client was not
    // regenerated against.
    const unknownPayload = payload as unknown as { __typename?: string } | null | undefined;
    console.warn("[cards-new-client] unexpected updateCard payload", {
      typename: unknownPayload?.__typename ?? null,
    });
    setOverwriteError(t("overwriteFailed"));
  }

  function handleCancelOverwrite() {
    setDuplicate(null);
    setOverwriteError(null);
  }

  function handlePickerSelect(newId: string) {
    setCreateUnexpected(false);
    // Preserve the sanitized ?return= param so the post-create navigation
    // intent survives a cardgroup switch. Only the already-sanitized returnTo
    // value is re-encoded here — raw searchParams.get("return") is never used
    // directly (see sanitizeReturnTo call above).
    const params = new URLSearchParams({ cardgroup: newId });
    if (returnTo !== null) params.set("return", returnTo);
    router.replace(`/cards/new?${params.toString()}`, { scroll: false });
  }

  return (
    <div className="space-y-6">
      <div className="flex items-center gap-3">
        <span className="text-sm font-medium text-muted-foreground">{t("cardgroupLabel")}</span>
        <CardgroupChip name={currentName} onChangeRequested={() => setPickerOpen(true)} />
      </div>

      <CardgroupPickerSheet
        open={pickerOpen}
        onOpenChange={setPickerOpen}
        selectedId={currentId}
        onSelect={handlePickerSelect}
        createReturnTo="/cards/new"
      />

      {currentId != null ? (
        <>
          {createUnexpected && <ErrorBanner>{t("addFailed")}</ErrorBanner>}
          <CardForm
            mode="create"
            idPrefix="cards-new-"
            defaultValues={{ front: "", back: "" }}
            submit={handleCreate}
            submitLabel={t("addCard")}
            submitting={creating}
            error={createError}
            onCancel={() => router.push(returnTo ?? `/cardgroups/${currentId}/cards`)}
          />
        </>
      ) : (
        <p className="text-sm text-muted-foreground">{t("selectCardgroupPrompt")}</p>
      )}

      {duplicate !== null && (
        <DuplicateOverwriteDialog
          duplicate={duplicate}
          onConfirm={handleOverwrite}
          onCancel={handleCancelOverwrite}
          loading={overwriting}
          error={overwriteError}
        />
      )}
    </div>
  );
}
