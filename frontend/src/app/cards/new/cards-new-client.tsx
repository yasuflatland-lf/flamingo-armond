"use client";

import { useRouter, useSearchParams } from "next/navigation";
import { useTranslations } from "next-intl";
import { useState } from "react";
import { CardgroupChip } from "@/app/cards/new/_components/cardgroup-chip";
import CardgroupPickerSheet from "@/app/cards/new/_components/cardgroup-picker-sheet";
import { CardForm } from "@/components/cardgroups/card-form";
import { DuplicateOverwriteDialog } from "@/components/cards/duplicate-overwrite-dialog";
import { ErrorBanner } from "@/components/ui/error-banner";
import { useAddCardMutations } from "@/features/cards/use-add-card-mutations";
import { useDuplicateOverwrite } from "@/features/cards/use-duplicate-overwrite";
import { useSetLastViewedCardgroup } from "@/features/learn/use-mark-last-viewed-cardgroup";
import { cardgroupEditPath, newCardPath, RETURN_TO_PARAM } from "@/lib/routes";
import { sanitizeReturnTo } from "@/lib/sanitize-return-to";

type Cardgroup = {
  id: string;
  name: string;
};

type Props = {
  initialCardgroupId: string | null;
  forcePickerOpen: boolean;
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

  const urlCardgroupId = searchParams.get("cardgroup");
  const currentId = urlCardgroupId ?? initialCardgroupId;

  // An untrusted returnTo could allow an open redirect.
  const returnTo: string | null = sanitizeReturnTo(searchParams.get(RETURN_TO_PARAM) ?? undefined);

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

  // A cardgroup deleted between render and submit can make setLastViewed fail.
  // That failure must not block navigation.
  function finishCreationAndNavigate() {
    if (!currentId) return;
    setLastViewed(currentId);
    router.push(returnTo ?? cardgroupEditPath(currentId));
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
    router.replace(newCardPath({ cardgroupId: newId, returnTo }), { scroll: false });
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
        createReturnTo={newCardPath()}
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
            onCancel={() => router.push(returnTo ?? cardgroupEditPath(currentId))}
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
