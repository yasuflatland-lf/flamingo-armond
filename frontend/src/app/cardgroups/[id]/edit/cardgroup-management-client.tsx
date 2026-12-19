"use client";

import { CardgroupCardsSection } from "@/app/cardgroups/[id]/edit/_components/cardgroup-cards-section";
import { CardgroupHeader } from "@/app/cardgroups/[id]/edit/_components/cardgroup-header";
import type { CardsByCardgroupConnectionQuery } from "@/generated/graphql";

type Props = {
  cardgroup: { id: string; name: string };
  initialConnection: CardsByCardgroupConnectionQuery["cardsByCardgroupConnection"] | null;
};

export function CardgroupManagementClient({ cardgroup, initialConnection }: Props) {
  return (
    <main className="p-8">
      <CardgroupCardsSection
        cardgroupId={cardgroup.id}
        cardgroupName={cardgroup.name}
        initialConnection={initialConnection}
        renderPageHeader={({ totalCount }) => (
          <CardgroupHeader cardgroup={cardgroup} totalCount={totalCount} />
        )}
      />
    </main>
  );
}
