// @vitest-environment happy-dom
import { screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { renderWithIntl } from "@/test/render-with-intl";
import { CardgroupManagementClient } from "./cardgroup-management-client";

vi.mock("@/app/cardgroups/[id]/edit/_components/cardgroup-header", () => ({
  CardgroupHeader: ({ totalCount }: { totalCount: number }) => (
    <span data-testid="header-total">{totalCount}</span>
  ),
}));
vi.mock("@/app/cardgroups/[id]/edit/_components/cardgroup-cards-section", () => ({
  CardgroupCardsSection: ({
    cardgroupId,
    initialConnection,
    renderPageHeader,
  }: {
    cardgroupId: string;
    initialConnection: { totalCount: number } | null;
    renderPageHeader: (args: { totalCount: number }) => React.ReactNode;
  }) => (
    <div data-testid="cards-section-stub">
      {renderPageHeader({ totalCount: initialConnection?.totalCount ?? 0 })}
      <span data-testid="cards-section-id">{cardgroupId}</span>
      <span data-testid="cards-section-total">{initialConnection?.totalCount ?? 0}</span>
    </div>
  ),
}));

const CARDGROUP = { id: "cg-1", name: "Spanish Vocab" };
const PAGE_INFO = {
  __typename: "PageInfo" as const,
  hasNextPage: false,
  hasPreviousPage: false,
  startCursor: null,
  endCursor: null,
};

describe("<CardgroupManagementClient>", () => {
  it("passes totalCount from renderPageHeader to CardgroupHeader via the render prop", () => {
    renderWithIntl(
      <CardgroupManagementClient
        cardgroup={CARDGROUP}
        initialConnection={{
          __typename: "CardConnection",
          edges: [],
          pageInfo: PAGE_INFO,
          totalCount: 5,
        }}
      />,
    );
    expect(screen.getByTestId("header-total")).toHaveTextContent("5");
    expect(screen.getByTestId("cards-section-id")).toHaveTextContent("cg-1");
  });

  it("uses a single <main> landmark", () => {
    renderWithIntl(
      <CardgroupManagementClient
        cardgroup={CARDGROUP}
        initialConnection={{
          __typename: "CardConnection",
          edges: [],
          pageInfo: PAGE_INFO,
          totalCount: 0,
        }}
      />,
    );
    expect(screen.getAllByRole("main")).toHaveLength(1);
  });
});
