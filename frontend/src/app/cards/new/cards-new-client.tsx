"use client";

import { useRouter, useSearchParams } from "next/navigation";
import { useTranslations } from "next-intl";
import { useState } from "react";
import { useAddCardMutations } from "@/app/cardgroups/[id]/edit/cards/use-add-card-mutations";
import { useSetLastViewedCardgroup } from "@/app/learn/use-mark-last-viewed-cardgroup";
import { CardForm } from "@/components/cardgroups/card-form";
import { CardgroupChip } from "@/components/cardgroups/cardgroup-chip";
import CardgroupPickerSheet from "@/components/cardgroups/cardgroup-picker-sheet";
import { DuplicateOverwriteDialog } from "@/components/cards/duplicate-overwrite-dialog";
import { ErrorBanner } from "@/components/ui/error-banner";
import { useDuplicateOverwrite } from "@/lib/cards/use-duplicate-overwrite";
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

  const { createCard, creating, createError, overwriteBack, overwriting } = useAddCardMutations();
  const [createUnexpected, setCreateUnexpected] = useState(false);
  const setLastViewed = useSetLastViewedCardgroup("[cards-new]");
  const {
    duplicate,
    offer,
    confirm,
    cancel,
    overwriting: confirmingOverwrite,
    overwriteError,
  } = useDuplicateOverwrite({
    overwriteBack,
    onOverwritten: finishCreationAndNavigate,
    overwriteFailedMessage: t("overwriteFailed"),
  });

  // Shared post-success tail for both the create and overwrite paths:
  // fire-and-forget the last-viewed hint (must not block the UI; setLastViewed
  // can fail typed when the cardgroup was deleted between page render and
  // submit), then navigate away. When a ?return= param was supplied (and
  // passed the open-redirect guard above), push to that path; otherwise push
  // to the cardgroup's cards list. See .claude/rules/pagination.md § "Frontend cache patterns".
  function finishCreationAndNavigate() {
    if (!currentId) return;
    setLastViewed(currentId);
    router.push(returnTo ?? `/cardgroups/${currentId}/cards`);
  }

  async function handleCreate(values: { front: string; back: string }) {
    setCreateUnexpected(false);
    if (!currentId) return;
    const outcome = await createCard(currentId, values);
    if (outcome.status === "success") {
      finishCreationAndNavigate();
    } else if (outcome.status === "duplicate") {
      offer({
        existingCardId: outcome.existingCardId,
        existingBack: outcome.existingBack,
        attemptedFront: values.front,
        attemptedBack: values.back,
      });
    } else if (outcome.status === "unexpected") {
      setCreateUnexpected(true);
    }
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
            submitting={creating || confirmingOverwrite}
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
          onConfirm={confirm}
          onCancel={cancel}
          loading={overwriting}
          error={overwriteError}
        />
      )}
    </div>
  );
}
