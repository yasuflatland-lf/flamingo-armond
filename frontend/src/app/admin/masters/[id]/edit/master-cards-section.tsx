"use client";

import { Import, Plus } from "lucide-react";
import { useTranslations } from "next-intl";
import type { ReactNode } from "react";
import { Button } from "@/components/ui/button";
import { SplitButtonMenu } from "@/components/ui/split-button-menu";
import type { AdminMasterCardsConnectionQuery } from "@/generated/graphql";
import { MasterCardsClient } from "./cards/master-cards-client";

type MasterCardsSectionProps = {
  masterId: string;
  deckName: string;
  initialConnection: AdminMasterCardsConnectionQuery["adminMasterCardsConnection"] | null;
  /**
   * Renders the deck-level page header (title / status badge / overflow menu)
   * with the live `totalCount`. Omitted → no page header.
   */
  renderPageHeader?: (args: { totalCount: number }) => ReactNode;
};

export function MasterCardsSection({
  masterId,
  deckName,
  initialConnection,
  renderPageHeader,
}: MasterCardsSectionProps) {
  const tCards = useTranslations("Cards");
  const tCardgroups = useTranslations("Cardgroups");

  // MasterCardsClient passes its live totalCount (read from the Apollo cache,
  // kept in sync with create / delete / fetchMore) into this render fn, so the
  // page header and the desktop toolbar stay current without a second useQuery.
  const renderHeader = ({
    totalCount,
    onAddCard,
    onBatchImport,
  }: {
    totalCount: number;
    onAddCard: () => void;
    onBatchImport: () => void;
  }) => (
    <div>
      {renderPageHeader?.({ totalCount })}
      {/* Mobile (<md): both Add card and Batch import live in the global header
          "+" Add menu; the page-header overflow is lifecycle-only. */}
      {/* Desktop (md+): Add card + a dropdown that folds in Batch import. */}
      <div className="mb-3 hidden justify-end md:flex">
        <div className="inline-flex">
          <Button
            type="button"
            variant="outline"
            size="sm"
            className="rounded-r-none"
            onClick={onAddCard}
            data-testid="master-add-card"
          >
            <Plus aria-hidden="true" className="h-4 w-4" />
            {tCards("addCard")}
          </Button>
          <SplitButtonMenu
            triggerLabel={tCardgroups("addMoreOptions")}
            data-testid="master-add-more-options"
            items={[
              {
                key: "add",
                icon: <Plus aria-hidden="true" className="h-4 w-4" />,
                label: tCards("addCard"),
                onSelect: onAddCard,
              },
              {
                key: "import",
                icon: <Import aria-hidden="true" className="h-4 w-4" />,
                label: tCardgroups("batchImport"),
                onSelect: onBatchImport,
                "data-testid": "master-batch-import-menuitem",
              },
            ]}
          />
        </div>
      </div>
    </div>
  );

  return (
    <section data-testid="master-cards-section" data-master-id={masterId}>
      <MasterCardsClient
        masterId={masterId}
        deckName={deckName}
        initialConnection={initialConnection}
        sectionHeader={renderHeader}
      />
    </section>
  );
}
