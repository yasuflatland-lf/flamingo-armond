"use client";

import { useTranslations } from "next-intl";
import type { ReactNode, RefObject } from "react";
import { useCallback, useEffect, useRef, useState } from "react";
import { BulkActionBar } from "@/components/cardgroups/bulk-action-bar";
import { CardForm } from "@/components/cardgroups/card-form";
import { CardRow } from "@/components/cardgroups/card-row";
import { CardSearchInput } from "@/components/cardgroups/card-search-input";
import type { SwipeableRowHandle } from "@/components/cardgroups/swipeable-row";
import { AddCardSheetContent } from "@/components/cards/add-card-sheet-content";
import { DuplicateOverwriteDialog } from "@/components/cards/duplicate-overwrite-dialog";
import { ConnectionListFooter } from "@/components/layout/connection-list-footer";
import { SearchTakeoverBar } from "@/components/search/search-takeover-bar";
import { Button } from "@/components/ui/button";
import { EmptyState } from "@/components/ui/empty-state";
import { ErrorBanner } from "@/components/ui/error-banner";
import { FormSheet, useFormSheetClose } from "@/components/ui/form-sheet";
import { useBulkSelection } from "@/hooks/use-bulk-selection";
import type { useHeaderTakeoverSearch } from "@/hooks/use-header-takeover-search";
import { getBackendErrorBanner } from "@/lib/apollo/errors";
import type { ValidationError } from "@/lib/apollo/mutation-outcome";
import type {
  CardFormValues,
  CardMutationOutcome,
  CreateCardOutcome,
} from "@/lib/cards/card-mutation-outcomes";
import { useCardSheetForm } from "@/lib/cards/use-card-sheet-form";
import {
  FLAMINGO_EVENT,
  type FlamingoEventName,
  subscribeFlamingo,
} from "@/lib/events/flamingo-events";
import { BULK_DELETE_MAX } from "@/schemas/limits";

function EditCardSheetContent({
  card,
  submit,
  submitting,
  error,
  validationError,
}: {
  card: { id: string; front: string; back: string };
  submit: (values: { front: string; back: string }) => Promise<void>;
  submitting: boolean;
  error: unknown;
  validationError: ValidationError | null;
}) {
  const close = useFormSheetClose();
  const tCommon = useTranslations("Common");

  return (
    <CardForm
      mode="edit"
      idPrefix={`edit-${card.id}-`}
      defaultValues={{ front: card.front, back: card.back }}
      submit={submit}
      submitLabel={tCommon("save")}
      submitting={submitting}
      error={error}
      validationError={validationError}
      onCancel={close}
    />
  );
}

const CardsEmptyState = ({ search, onClear }: { search: string | null; onClear: () => void }) => {
  const t = useTranslations("Cards");
  return search !== null ? (
    <EmptyState
      className="rounded-md p-6"
      testId="cards-empty-search"
      body={t("noMatch", { search })}
      actions={
        <Button
          type="button"
          variant="outline"
          size="sm"
          onClick={onClear}
          data-testid="cards-clear-search"
        >
          {t("clearSearch")}
        </Button>
      }
    />
  ) : (
    <EmptyState className="rounded-md p-6" testId="cards-empty" body={t("addSomeCards")} />
  );
};

export type SectionHeaderArgs = {
  totalCount: number;
  onAddCard: () => void;
  onBatchImport: () => void;
};

type CardListEdge = { cursor: string; node: { id: string; front: string; back: string } };

interface CardListConnection {
  edges: CardListEdge[];
  pageInfo: { hasNextPage: boolean };
  totalCount: number;
  fetchingMore: boolean;
  fetchMoreError: string | null;
  retryFetchMore: () => void;
  sentinelRef: RefObject<HTMLDivElement | null>;
  queryError: unknown;
}

interface CardListMutations {
  createCard: (values: CardFormValues) => Promise<CreateCardOutcome>;
  overwriteBack: (id: string, back: string) => Promise<CardMutationOutcome>;
  overwriting: boolean;
  updateCard: (id: string, values: CardFormValues) => Promise<CardMutationOutcome>;
  deleteRow: (cardId: string, label: string) => void;
  deleteCards: (ids: string[]) => Promise<unknown>;
  creating: boolean;
  updating: boolean;
  bulkDeleting: boolean;
  createError: unknown;
  updateError: unknown;
  bulkDeleteError: unknown;
  deleteRowError: unknown;
  resetCreateCard: () => void;
}

export interface CardListScreenProps {
  search: ReturnType<typeof useHeaderTakeoverSearch>;
  connection: CardListConnection;
  mutations: CardListMutations;
  ownerId: string;
  addCardEvent: { name: FlamingoEventName; matches: (detail: unknown) => boolean };
  bulkDeleteLog: { scope: string; ownerKey: string };
  sectionHeader: (args: SectionHeaderArgs) => ReactNode;
  importSheetTitle: ReactNode;
  renderImportForm: (args: { onImported: () => void; onCancel: () => void }) => ReactNode;
}

export function CardListScreen({
  search,
  connection,
  mutations,
  ownerId,
  addCardEvent,
  bulkDeleteLog,
  sectionHeader,
  importSheetTitle,
  renderImportForm,
}: CardListScreenProps) {
  const t = useTranslations("Cards");
  const tCommon = useTranslations("Common");

  const {
    edges,
    pageInfo,
    totalCount,
    fetchingMore,
    fetchMoreError,
    retryFetchMore,
    sentinelRef,
    queryError,
  } = connection;
  const {
    createCard,
    overwriteBack,
    overwriting,
    updateCard,
    deleteRow,
    deleteCards,
    creating,
    updating,
    bulkDeleting,
    createError,
    updateError,
    bulkDeleteError,
    deleteRowError,
    resetCreateCard,
  } = mutations;

  const [batchImportOpen, setBatchImportOpen] = useState(false);
  const rowRefs = useRef<Map<string, RefObject<SwipeableRowHandle | null>>>(new Map());
  const selection = useBulkSelection<string>();

  const sheet = useCardSheetForm({
    createCard,
    overwriteBack,
    overwriteFailedMessage: t("overwriteFailed"),
    updateCard,
    resetCreateCard,
    addFailedMessage: t("addFailed"),
    saveFailedMessage: t("saveFailed"),
  });

  const queryBannerError = queryError
    ? (getBackendErrorBanner(queryError) ?? t("loadError"))
    : null;
  const bulkDeleteBannerError = bulkDeleteError
    ? (getBackendErrorBanner(bulkDeleteError) ?? t("bulkDeleteError"))
    : null;
  const deleteRowBannerError =
    deleteRowError !== null ? (getBackendErrorBanner(deleteRowError) ?? t("deleteError")) : null;

  const closeOtherRows = useCallback((exceptCardId: string) => {
    for (const [id, ref] of rowRefs.current.entries()) {
      if (id !== exceptCardId) ref.current?.close();
    }
  }, []);

  // Stable row callbacks keep search keystrokes from re-rendering all accumulated gesture rows.
  const cardDeletedLabel = t("cardDeleted");
  const getRowRef = useCallback((id: string): RefObject<SwipeableRowHandle | null> => {
    let ref = rowRefs.current.get(id);
    if (!ref) {
      ref = { current: null };
      rowRefs.current.set(id, ref);
    }
    return ref;
  }, []);
  const handleEditRow = useCallback(
    (id: string) => {
      closeOtherRows(id);
      sheet.beginEdit(id);
    },
    [closeOtherRows, sheet.beginEdit],
  );
  const handleDeleteRow = useCallback(
    (id: string) => deleteRow(id, cardDeletedLabel),
    [deleteRow, cardDeletedLabel],
  );

  const editingCard = edges.find((edge) => edge.node.id === sheet.editingId)?.node;

  const openBatchImport = useCallback(() => setBatchImportOpen(true), []);
  const closeBatchImport = useCallback(() => setBatchImportOpen(false), []);

  useEffect(() => {
    return subscribeFlamingo(addCardEvent.name, (detail, event) => {
      if (!addCardEvent.matches(detail)) return;
      event.preventDefault();
      sheet.openAddSheet();
    });
  }, [addCardEvent, sheet.openAddSheet]);

  useEffect(() => {
    return subscribeFlamingo(FLAMINGO_EVENT.batchImport, (detail) => {
      if (detail?.ownerId !== ownerId) return;
      openBatchImport();
    });
  }, [ownerId, openBatchImport]);

  async function handleBulkDelete() {
    const ids = Array.from(selection.selectedIds);
    try {
      await deleteCards(ids);
      selection.clearSelection();
    } catch (err) {
      console.error(`${bulkDeleteLog.scope} bulk delete rejection`, {
        name: err instanceof Error ? err.name : "unknown",
        [bulkDeleteLog.ownerKey]: ownerId,
        ids,
      });
    }
  }

  const headerNode = sectionHeader({
    totalCount,
    onAddCard: sheet.openAddSheet,
    onBatchImport: openBatchImport,
  });

  return (
    <>
      <SearchTakeoverBar
        open={search.searchOpen}
        value={search.input}
        onChange={search.setInput}
        onClear={search.clear}
        onClose={search.closeSearch}
        placeholder={t("searchPlaceholder")}
        ariaLabel={t("searchAriaLabel")}
      />
      <div className="space-y-3">
        {queryBannerError && (
          <ErrorBanner data-testid="cards-query-error">{queryBannerError}</ErrorBanner>
        )}
        {deleteRowBannerError && (
          <ErrorBanner data-testid="cards-delete-error">{deleteRowBannerError}</ErrorBanner>
        )}
        {bulkDeleteBannerError && (
          <ErrorBanner data-testid="cards-bulk-delete-error">{bulkDeleteBannerError}</ErrorBanner>
        )}

        <section>
          {headerNode}

          <CardSearchInput value={search.input} onChange={search.setInput} />

          {selection.count > 0 && (
            <BulkActionBar
              count={selection.count}
              limit={BULK_DELETE_MAX}
              busy={bulkDeleting}
              onConfirm={handleBulkDelete}
              onClear={selection.clearSelection}
            />
          )}

          {edges.length === 0 ? (
            <CardsEmptyState search={search.query} onClear={search.clear} />
          ) : (
            <ul className="space-y-3">
              {edges.map((edge) => {
                const card = edge.node;
                return (
                  <li key={card.id} className="rounded-md border border-border overflow-hidden">
                    <CardRow
                      card={card}
                      rowRef={getRowRef(card.id)}
                      selected={selection.isSelected(card.id)}
                      disabled={selection.count > 0 || sheet.editingId === card.id}
                      onSelectToggle={selection.toggleSelected}
                      onEdit={handleEditRow}
                      onDelete={handleDeleteRow}
                    />
                  </li>
                );
              })}
            </ul>
          )}

          <FormSheet
            title={t("addCard")}
            open={sheet.addOpen}
            onOpenChange={sheet.onAddOpenChange}
            submitting={creating || sheet.overwriting}
            dirty={sheet.addDirty}
            confirmOnDismiss
          >
            <AddCardSheetContent
              key={`add-card-${sheet.createNonce}`}
              idPrefix="add-card-"
              submit={sheet.handleCreate}
              submitting={creating || sheet.overwriting}
              error={createError}
              validationError={sheet.createValidationError}
              onDirtyChange={sheet.onAddDirtyChange}
              addedCount={sheet.addedCount}
            />
          </FormSheet>

          {sheet.duplicate !== null && (
            <DuplicateOverwriteDialog
              duplicate={sheet.duplicate}
              onConfirm={sheet.confirmOverwrite}
              onCancel={sheet.cancelOverwrite}
              loading={overwriting}
              error={sheet.overwriteError}
            />
          )}

          <FormSheet
            title={importSheetTitle}
            open={batchImportOpen}
            onOpenChange={setBatchImportOpen}
            size="lg"
          >
            {renderImportForm({ onImported: closeBatchImport, onCancel: closeBatchImport })}
          </FormSheet>

          <FormSheet
            title={t("editCard")}
            open={editingCard !== undefined}
            onOpenChange={sheet.onEditOpenChange}
            submitting={updating}
            confirmOnDismiss={false}
          >
            {editingCard ? (
              <EditCardSheetContent
                card={editingCard}
                submit={(values) => sheet.handleUpdate(editingCard.id, values)}
                submitting={updating}
                error={updateError}
                validationError={sheet.rowValidationError}
              />
            ) : null}
          </FormSheet>

          <ConnectionListFooter
            sentinelRef={sentinelRef}
            fetchMoreError={fetchMoreError}
            onRetry={retryFetchMore}
            fetchingMore={fetchingMore}
            hasNextPage={pageInfo.hasNextPage}
            retryLabel={tCommon("retry")}
            loadingMoreLabel={t("loadingMore")}
            testIdPrefix="cards"
          />
        </section>
      </div>
    </>
  );
}
