"use client";

import { useMutation } from "@apollo/client/react";
import { useRouter } from "next/navigation";
import { useTranslations } from "next-intl";
import { useEffect, useState } from "react";
import { CardgroupForm } from "@/app/cardgroups/_components/cardgroup-form";
import { ErrorBanner } from "@/components/ui/error-banner";
import { isTargetIdField } from "@/lib/apollo/errors";
import type { ValidationError } from "@/lib/apollo/mutation-outcome";
import { useBackendErrorText } from "@/lib/apollo/use-backend-error-text";
import { UpdateCardgroupMutation } from "../../../queries";

type Props = {
  cardgroup: { id: string; name: string };
  onSaved: () => void;
  onSubmittingChange?: (submitting: boolean) => void;
};

export function CardgroupRenameForm({ cardgroup, onSaved, onSubmittingChange }: Props) {
  const router = useRouter();
  const { bannerOf } = useBackendErrorText();
  const tErrors = useTranslations("Errors");
  const tValidation = useTranslations("Validation");
  const tCommon = useTranslations("Common");

  const [validationError, setValidationError] = useState<ValidationError | null>(null);

  const [bannerMessage, setBannerMessage] = useState<string | null>(null);

  const [updateCardgroup, { loading: updating }] = useMutation(UpdateCardgroupMutation);

  useEffect(() => {
    onSubmittingChange?.(updating);
  }, [onSubmittingChange, updating]);

  useEffect(
    () => () => {
      onSubmittingChange?.(false);
    },
    [onSubmittingChange],
  );

  async function handleSave(values: { name: string }) {
    setValidationError(null);
    setBannerMessage(null);

    const result = await updateCardgroup({
      variables: { id: cardgroup.id, input: { name: values.name } },
    }).catch((err) => {
      console.error("[CardgroupRenameForm] update rejection", {
        name: err instanceof Error ? err.name : "unknown",
        cardgroupId: cardgroup.id,
      });
      setBannerMessage(
        bannerOf(err, tCommon("somethingWentWrong")) ?? tCommon("somethingWentWrong"),
      );
      return null;
    });

    if (!result) return;

    const payload = result.data?.updateCardgroup;

    if (payload?.__typename === "InputValidationError") {
      if (payload.field === "name") {
        setValidationError({ field: payload.field, message: tValidation("rejected") });
      } else {
        setBannerMessage(
          isTargetIdField(payload.field) ? tErrors("notFound") : tValidation("rejected"),
        );
      }
      return;
    }

    if (payload?.__typename === "UpdateCardgroupSuccess") {
      onSaved();
      // The server-rendered header needs to show the new name immediately.
      router.refresh();
      return;
    }

    // The server may return a union variant missing from the generated client.
    const unknownPayload = payload as unknown as { __typename?: string } | null | undefined;
    console.warn("[CardgroupRenameForm] unexpected updateCardgroup payload", {
      typename: unknownPayload?.__typename ?? null,
    });
    setBannerMessage(tCommon("somethingWentWrong"));
  }

  return (
    <div className="space-y-4">
      {bannerMessage ? <ErrorBanner>{bannerMessage}</ErrorBanner> : null}
      <CardgroupForm
        mode="edit"
        defaultValues={{ name: cardgroup.name }}
        submit={handleSave}
        submitting={updating}
        validationError={validationError}
      />
    </div>
  );
}
