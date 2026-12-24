"use client";

import { useApolloClient } from "@apollo/client/react";
import { Plus } from "lucide-react";
import { useTranslations } from "next-intl";
import { useCallback, useEffect, useState } from "react";
import { CardgroupForm } from "@/app/cardgroups/_components/cardgroup-form";
import { CardgroupListItem } from "@/app/cardgroups/_components/cardgroup-list-item";
import { CardgroupsToolbar } from "@/app/cardgroups/_components/cardgroups-toolbar";
import { PaginatedListScreen } from "@/components/layout/paginated-list-screen";
import { AuthErrorBanner } from "@/components/ui/auth-error-banner";
import { Button } from "@/components/ui/button";
import { ErrorBanner } from "@/components/ui/error-banner";
import { FormSheet, useFormSheetClose } from "@/components/ui/form-sheet";
import { hasSeededMyCardgroups, markMyCardgroupsSeeded } from "@/features/cardgroups/cache";
import { CARDGROUPS_DEFAULT_VARS } from "@/features/cardgroups/documents";
import { formatCardgroupLimit } from "@/features/cardgroups/quota";
import {
  MyCardgroupsConnectionDocument,
  type MyCardgroupsConnectionQuery,
} from "@/generated/graphql";
import { useHeaderTakeoverSearch } from "@/hooks/use-header-takeover-search";
import type { MutationAuthKind } from "@/lib/apollo/errors";
import type { ValidationError } from "@/lib/apollo/mutation-outcome";
import { FLAMINGO_EVENT, subscribeFlamingo } from "@/lib/events/flamingo-events";
import {
  defineListConnectionConfig,
  useSearchableConnection,
} from "@/lib/pagination/use-searchable-connection";
import { useSeedConnectionCache } from "@/lib/pagination/use-seed-connection-cache";
import { useUndoDelete } from "@/lib/undo-delete";
import { useCreateCardgroupForm } from "./use-create-cardgroup-form";
import { useDeleteCardgroup } from "./use-delete-cardgroup";

type Connection = MyCardgroupsConnectionQuery["myCardgroupsConnection"];

interface CardgroupsClientProps {
  initialConnection: Connection | null;
}

const CARDGROUPS_CONNECTION_CONFIG = defineListConnectionConfig({
  document: MyCardgroupsConnectionDocument,
  connectionField: "myCardgroupsConnection",
  defaultVars: CARDGROUPS_DEFAULT_VARS,
  logScope: "[cardgroups]",
  surfaceBackendFetchMoreError: true,
  skeletonOnFirstLoadOnly: false,
});

function CreateCardgroupSheetContent({
  submit,
  submitting,
  validationError,
  authError,
  unexpectedError,
  limitError,
  onDirtyChange,
}: {
  submit: (values: { name: string }) => Promise<void>;
  submitting: boolean;
  validationError: ValidationError | null;
  authError: MutationAuthKind | null;
  unexpectedError: string | null;
  limitError: string | null;
  onDirtyChange: (dirty: boolean) => void;
}) {
  const close = useFormSheetClose();
  const t = useTranslations("Cardgroups");
  const tCommon = useTranslations("Common");

  return (
    <div className="space-y-4">
      {authError ? (
        <AuthErrorBanner
          testId="cardgroup-create-auth-error"
          message={authError === "unauthenticated" ? t("sessionExpired") : t("noPermission")}
          signInLabel={t("signInAgain")}
        />
      ) : null}

      {limitError ? (
        <ErrorBanner data-testid="cardgroup-create-limit-error">{limitError}</ErrorBanner>
      ) : null}

      {unexpectedError ? (
        <ErrorBanner data-testid="cardgroup-create-unexpected-error">{unexpectedError}</ErrorBanner>
      ) : null}

      <CardgroupForm
        mode="create"
        defaultValues={{ name: "" }}
        submit={submit}
        submitting={submitting}
        validationError={validationError}
        onDirtyChange={onDirtyChange}
        secondarySlot={
          <Button type="button" variant="outline" onClick={close}>
            {tCommon("cancel")}
          </Button>
        }
      />
    </div>
  );
}

export default function CardgroupsClient({ initialConnection }: CardgroupsClientProps) {
  const t = useTranslations("Cardgroups");
  const tCommon = useTranslations("Common");
  const search = useHeaderTakeoverSearch();
  const searchQuery = search.query;

  const { isDeleting } = useUndoDelete();
  const { deleteCardgroup } = useDeleteCardgroup();

  const {
    submit: submitCreateCardgroup,
    loading: creating,
    validationError: addValidationError,
    authError: addAuthError,
    limitError,
    unexpectedError,
    reset: resetCreateForm,
  } = useCreateCardgroupForm();
  const [addOpen, setAddOpen] = useState(false);
  const [addDirty, setAddDirty] = useState(false);

  const addLimitError = limitError ? formatCardgroupLimit(t, limitError) : null;
  const addUnexpectedError = unexpectedError ? tCommon("somethingWentWrong") : null;

  const openAddSheet = useCallback(() => {
    resetCreateForm();
    setAddDirty(false);
    setAddOpen(true);
  }, [resetCreateForm]);

  useEffect(() => {
    return subscribeFlamingo(FLAMINGO_EVENT.addCardgroup, (_detail, event) => {
      event.preventDefault();
      openAddSheet();
    });
  }, [openAddSheet]);

  async function handleCreateCardgroup(values: { name: string }) {
    const outcome = await submitCreateCardgroup(values);

    if (outcome.status === "success") {
      setAddDirty(false);
      setAddOpen(false);
    }
  }

  const apollo = useApolloClient();
  const [seedMode] = useState<"fill" | "replace">(() =>
    hasSeededMyCardgroups(apollo.cache) ? "fill" : "replace",
  );
  const [seedConnection] = useState(() => {
    if (!initialConnection) return null;
    const edges = initialConnection.edges.filter((edge) => !isDeleting(edge.node.id));
    const removedCount = initialConnection.edges.length - edges.length;
    if (removedCount === 0) return initialConnection;
    return {
      ...initialConnection,
      edges,
      totalCount: Math.max(0, (initialConnection.totalCount ?? 0) - removedCount),
    };
  });

  // Mismatched SSR and client query variables silently split the cache.
  useSeedConnectionCache({
    document: MyCardgroupsConnectionDocument,
    variables: CARDGROUPS_DEFAULT_VARS,
    data: { myCardgroupsConnection: seedConnection },
    mode: seedMode,
    warnScope: "cardgroups-client",
  });

  useEffect(() => {
    markMyCardgroupsSeeded(apollo.cache);
  }, [apollo.cache]);

  const connection = useSearchableConnection(CARDGROUPS_CONNECTION_CONFIG, {
    searchQuery,
    fetchMoreErrorMessage: t("fetchMoreError"),
  });
  const { edges } = connection;

  return (
    <PaginatedListScreen
      search={{
        search,
        placeholder: t("filterPlaceholder"),
        ariaLabel: t("filterAriaLabel"),
      }}
      desktopSearch={
        <CardgroupsToolbar searchInput={search.input} onSearchInputChange={search.setInput} />
      }
      title={t("myCardgroups")}
      connection={connection}
      primaryActions={
        <Button
          type="button"
          variant="brand"
          className="hidden md:inline-flex"
          onClick={openAddSheet}
          data-testid="cardgroups-header-new-btn"
        >
          <span>{t("newCardgroup")}</span>
          <Plus aria-hidden="true" />
        </Button>
      }
      copy={{
        loadingMore: t("loadingMore"),
        viewForbidden: tCommon("forbidden"),
        sessionExpired: t("sessionExpired"),
        signInAgain: t("signInAgain"),
        retry: tCommon("retry"),
      }}
      firstLoad={{ mode: "inline", label: tCommon("loading") }}
      emptyState={
        <div
          className="flex flex-col items-center gap-3 py-8 text-center"
          data-testid="cardgroups-empty"
        >
          <p className="text-sm text-muted-foreground">{t("noCardgroupsYet")}</p>
          <Button
            type="button"
            variant="brand"
            onClick={openAddSheet}
            data-testid="cardgroups-empty-cta"
          >
            <span>{t("newCardgroup")}</span>
            <Plus aria-hidden="true" />
          </Button>
        </div>
      }
      emptySearchState={
        <p className="text-sm text-muted-foreground" data-testid="cardgroups-empty-search">
          {t("noMatch", { query: searchQuery ?? "" })}
        </p>
      }
      testIdPrefix="cardgroups"
    >
      {edges.length > 0 && (
        <ul className="space-y-3" data-testid="cardgroups-list">
          {edges.map((edge) => (
            <CardgroupListItem
              key={edge.node.id}
              id={edge.node.id}
              name={edge.node.name}
              updatedAt={edge.node.updatedAt as string}
              onDelete={(id, name) => deleteCardgroup({ id, name })}
            />
          ))}
        </ul>
      )}

      <FormSheet
        title={t("newCardgroup")}
        open={addOpen}
        onOpenChange={(nextOpen) => {
          setAddOpen(nextOpen);
          if (!nextOpen) {
            setAddDirty(false);
            resetCreateForm();
          }
        }}
        submitting={creating}
        dirty={addDirty}
        confirmOnDismiss
        size="sm"
      >
        <CreateCardgroupSheetContent
          submit={handleCreateCardgroup}
          submitting={creating}
          validationError={addValidationError}
          authError={addAuthError}
          unexpectedError={addUnexpectedError}
          limitError={addLimitError}
          onDirtyChange={setAddDirty}
        />
      </FormSheet>
    </PaginatedListScreen>
  );
}
