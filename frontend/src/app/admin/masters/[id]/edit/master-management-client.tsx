"use client";

import type { AdminMasterCardsConnectionQuery } from "@/generated/graphql";
import { MasterCardsSection } from "./master-cards-section";
import { MasterEditHeader } from "./master-edit-header";
import type { AdminMasterDeck } from "./queries";

type Props = {
  master: AdminMasterDeck;
  initialConnection: AdminMasterCardsConnectionQuery["adminMasterCardsConnection"] | null;
};

export function MasterManagementClient({ master, initialConnection }: Props) {
  return (
    <main className="p-8">
      {/* The header is rendered inside the cards section via the render-prop so
          its card count tracks the live Apollo-cache totalCount; no count state
          is lifted into this component. */}
      <MasterCardsSection
        masterId={master.id}
        deckName={master.name}
        initialConnection={initialConnection}
        renderPageHeader={({ totalCount }) => (
          <MasterEditHeader master={master} cardCount={totalCount} />
        )}
      />
    </main>
  );
}
