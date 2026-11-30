"use client";

import type { CardConnectionPageInfo, CardEdge } from "@/app/cardgroups/[id]/cards/cards-client";
import { CardgroupCardsSection } from "@/app/cardgroups/[id]/edit/_components/cardgroup-cards-section";
import { CardgroupHeader } from "@/app/cardgroups/[id]/edit/_components/cardgroup-header";

type Props = {
  cardgroup: { id: string; name: string };
  initialEdges: CardEdge[];
  initialPageInfo: CardConnectionPageInfo;
  initialTotalCount: number;
};

export function CardgroupManagementClient({
  cardgroup,
  initialEdges,
  initialPageInfo,
  initialTotalCount,
}: Props) {
  return (
    <main className="p-8">
      <CardgroupCardsSection
        cardgroupId={cardgroup.id}
        cardgroupName={cardgroup.name}
        initialEdges={initialEdges}
        initialPageInfo={initialPageInfo}
        initialTotalCount={initialTotalCount}
        renderPageHeader={({ totalCount }) => (
          <CardgroupHeader cardgroup={cardgroup} totalCount={totalCount} />
        )}
      />
    </main>
  );
}
