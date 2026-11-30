import type { Metadata } from "next";
import { redirect } from "next/navigation";
import {
  CardsByCardgroupConnectionQuery,
  cardsDefaultVars,
} from "@/app/cardgroups/[id]/edit/cards/queries";
import { CardgroupQuery } from "@/app/cardgroups/queries";
import type {
  CardgroupQuery as CardgroupQueryType,
  CardsByCardgroupConnectionQuery as CardsByCardgroupConnectionQueryType,
} from "@/generated/graphql";
import { isBadUserInputGraphQLError, redirectIfAuthError } from "@/lib/apollo/graphql-errors";
import { gqlFetch } from "@/lib/apollo/server";
import { requireAuthenticated } from "@/lib/supabase/auth-status";
import { CardgroupManagementClient } from "./cardgroup-management-client";

// Per-user private route — must not be indexed.
export const metadata: Metadata = { robots: { index: false, follow: false } };

type Props = {
  params: Promise<{ id: string }>;
};

export default async function EditCardgroupPage({ params }: Props) {
  const { id } = await params;

  await requireAuthenticated("/login");

  let cardgroupData: CardgroupQueryType | null = null;
  let connectionData: CardsByCardgroupConnectionQueryType | null = null;

  try {
    [cardgroupData, connectionData] = await Promise.all([
      gqlFetch(CardgroupQuery, { variables: { id }, revalidate: 0 }),
      gqlFetch(CardsByCardgroupConnectionQuery, {
        variables: cardsDefaultVars(id),
        revalidate: 0,
      }),
    ]);
  } catch (err) {
    redirectIfAuthError(err, "/login");
    // The connection query authorizes the cardgroup in the usecase layer
    // (authorizeCardgroupOrBadInput), so an unknown or deleted cardgroup
    // surfaces as BAD_USER_INPUT before CardgroupQuery's null result is
    // observable — redirect a stale bookmark to the listing instead of
    // crashing to the error boundary. A foreign-owned id surfaces as
    // UNAUTHENTICATED and is handled by redirectIfAuthError above.
    if (isBadUserInputGraphQLError(err)) redirect("/cardgroups");
    console.error("[cardgroups/:id/edit] gqlFetch failed:", {
      name: err instanceof Error ? err.name : "unknown",
    });
    throw err;
  }

  if (!cardgroupData?.cardgroup) redirect("/cardgroups");

  const cardgroup = cardgroupData.cardgroup;
  const initialEdges = connectionData?.cardsByCardgroupConnection.edges ?? [];
  const initialPageInfo = connectionData?.cardsByCardgroupConnection.pageInfo ?? {
    hasNextPage: false,
    hasPreviousPage: false,
    startCursor: null,
    endCursor: null,
  };
  const initialTotalCount = connectionData?.cardsByCardgroupConnection.totalCount ?? 0;

  return (
    <CardgroupManagementClient
      cardgroup={{ id: cardgroup.id, name: cardgroup.name }}
      initialEdges={initialEdges}
      initialPageInfo={initialPageInfo}
      initialTotalCount={initialTotalCount}
    />
  );
}
