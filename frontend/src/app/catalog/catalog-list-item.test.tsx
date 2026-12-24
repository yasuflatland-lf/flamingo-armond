// @vitest-environment happy-dom
import { screen } from "@testing-library/react";
import fc from "fast-check";
import { describe, expect, it } from "vitest";
import { CatalogDeckFieldsFragment } from "@/features/catalog/documents";
import { makeFragmentData } from "@/generated/fragment-masking";
import { renderWithIntl } from "@/test/render-with-intl";
import { CatalogListItem } from "./catalog-list-item";

const FULL_NODE = makeFragmentData(
  {
    __typename: "MasterCardgroup" as const,
    id: "m-1",
    name: "Business English",
    description: "Professional vocabulary",
    cardCount: 1245,
  },
  CatalogDeckFieldsFragment,
);

const BARE_NODE = makeFragmentData(
  {
    __typename: "MasterCardgroup" as const,
    id: "m-2",
    name: "JLPT N3 Kanji",
    description: null,
    cardCount: 100,
  },
  CatalogDeckFieldsFragment,
);

function renderItem(node: typeof FULL_NODE) {
  renderWithIntl(
    <ul>
      <CatalogListItem node={node} />
    </ul>,
  );
}

describe("<CatalogListItem>", () => {
  it("renders the grouped card count and the singular unit only for one card (property)", () => {
    const cardCounts = fc.oneof(fc.constantFrom(0, 1, 2, 999, 1000), fc.nat({ max: 10_000_000 }));

    fc.assert(
      fc.property(cardCounts, (cardCount) => {
        const node = makeFragmentData(
          {
            __typename: "MasterCardgroup" as const,
            id: "m-p",
            name: "Property Deck",
            description: null,
            cardCount,
          },
          CatalogDeckFieldsFragment,
        );
        const view = renderWithIntl(
          <ul>
            <CatalogListItem node={node} />
          </ul>,
        );
        try {
          expect(
            screen.getByText(new Intl.NumberFormat("en").format(cardCount)),
          ).toBeInTheDocument();
          expect(screen.getByText(cardCount === 1 ? "card" : "cards")).toBeInTheDocument();
        } finally {
          view.unmount();
        }
      }),
      { examples: [[0], [1], [999], [1000], [1245]] },
    );
  });

  it("renders the name and stat when the deck has no description", () => {
    renderItem(BARE_NODE);
    expect(screen.getByText("JLPT N3 Kanji")).toBeInTheDocument();
    expect(screen.getByText("100")).toBeInTheDocument();
  });

  it("renders the whole row as a single link to the deck-detail page", () => {
    renderItem(FULL_NODE);
    const row = screen.getByTestId("catalog-row-m-1");
    expect(row).toHaveAttribute("href", "/catalog/m-1");
    expect(row).toHaveAttribute("aria-label", "View Business English");
  });

  it("renders no Import or View button (actions moved to the detail page)", () => {
    renderItem(FULL_NODE);
    expect(screen.queryByRole("button")).toBeNull();
    expect(screen.getByText("›")).toHaveAttribute("aria-hidden", "true");
  });

  it("keeps the description in the DOM (revealed on hover/focus via CSS)", () => {
    renderItem(FULL_NODE);
    const desc = screen.getByTestId("catalog-row-desc-m-1");
    expect(desc).toHaveTextContent("Professional vocabulary");
  });

  it("renders no description node when the deck has none", () => {
    renderItem(BARE_NODE);
    expect(screen.queryByTestId("catalog-row-desc-m-2")).toBeNull();
  });
});
