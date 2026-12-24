"use client";

import { InMemoryCache } from "@apollo/client";
import { useApolloClient } from "@apollo/client/react";
import { useTranslations } from "next-intl";
import { toast } from "sonner";
import {
  reinsertConnectionEdgeAcrossVariants,
  removeConnectionEdgeAcrossVariants,
  takeConnectionEdgeAcrossVariants,
} from "@/lib/apollo/connection-cache";
import { useBackendErrorText } from "@/lib/apollo/use-backend-error-text";
import { useUndoDelete } from "@/lib/undo-delete";
import { DeleteCardgroupMutation } from "./queries";

export function useDeleteCardgroup(): {
  deleteCardgroup(target: { id: string; name: string }): void;
} {
  const client = useApolloClient();
  const { bannerOf } = useBackendErrorText();
  const t = useTranslations("Cardgroups");
  const { isDeleting, scheduleDelete } = useUndoDelete();

  function deleteCardgroup({ id, name }: { id: string; name: string }) {
    if (isDeleting(id)) return;

    const { cache } = client;
    const target = { connectionField: "myCardgroupsConnection", id };
    const removed = takeConnectionEdgeAcrossVariants(cache, target);

    // The saved edges reference the normalized deck. Keep it reachable if
    // another delete runs garbage collection before this one settles.
    const normalizedCache = cache instanceof InMemoryCache ? cache : undefined;
    const retainedId =
      removed.length > 0 ? normalizedCache?.identify({ __typename: "Cardgroup", id }) : undefined;
    if (retainedId) normalizedCache?.retain(retainedId);
    const release = () => {
      if (retainedId) normalizedCache?.release(retainedId);
    };

    scheduleDelete({
      id,
      label: t("cardgroupDeleted", { name }),
      retainAcrossNavigation: true,
      optimisticRollback: () => {
        try {
          reinsertConnectionEdgeAcrossVariants(cache, { ...target, removed });
        } finally {
          release();
        }
      },
      commitDelete: async () => {
        const { data } = await client.mutate({
          mutation: DeleteCardgroupMutation,
          variables: { id },
        });
        release();
        if (data?.deleteCardgroup) {
          removeConnectionEdgeAcrossVariants(cache, { ...target, entityTypename: "Cardgroup" });
        }
      },
      onCommitFailed: (err) =>
        toast.error(bannerOf(err, t("deleteReloadError")) ?? t("deleteReloadError")),
    });
  }

  return { deleteCardgroup };
}
