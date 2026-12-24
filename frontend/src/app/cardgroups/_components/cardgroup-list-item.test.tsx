// @vitest-environment happy-dom
import { MockedProvider } from "@apollo/client/testing/react";
import { screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { renderWithIntl } from "@/test/render-with-intl";
import jaMessages from "../../../../messages/ja.json";
import { CardgroupListItem } from "./cardgroup-list-item";

function stubMatchMedia(reducedMotion: boolean) {
  Object.defineProperty(window, "matchMedia", {
    writable: true,
    configurable: true,
    value: vi.fn().mockImplementation((query: string) => ({
      matches: query.includes("prefers-reduced-motion") ? reducedMotion : false,
      media: query,
      onchange: null,
      addEventListener: vi.fn(),
      removeEventListener: vi.fn(),
      addListener: vi.fn(),
      removeListener: vi.fn(),
      dispatchEvent: vi.fn(),
    })),
  });
}

stubMatchMedia(false);

function renderItem(
  props: {
    id: string;
    name: string;
    updatedAt: string;
    onDelete?: (id: string, name: string) => void;
  },
  intl?: { locale: "en" | "ja"; messages: typeof jaMessages },
) {
  const { onDelete = vi.fn(), ...rest } = props;
  renderWithIntl(
    <MockedProvider mocks={[]}>
      <ul>
        <CardgroupListItem {...rest} onDelete={onDelete} />
      </ul>
    </MockedProvider>,
    intl,
  );
}

describe("<CardgroupListItem>", () => {
  const fixedDate = "2024-06-15T10:00:00.000Z";

  it("renders a link to /cardgroups/[id]/edit (canonical management screen)", () => {
    renderItem({ id: "cg-1", name: "My Flashcards", updatedAt: fixedDate });
    const link = screen.getByRole("link", { name: /^My Flashcards/i });
    expect(link).toHaveAttribute("href", "/cardgroups/cg-1/edit");
  });

  it("renders formatted date text", () => {
    renderItem({ id: "cg-1", name: "My Flashcards", updatedAt: fixedDate });
    expect(screen.getByText(/Updated/)).toBeInTheDocument();
    expect(screen.getByText(/Jun 15, 2024/)).toBeInTheDocument();
  });

  it("renders the Japanese updated-at copy under the ja locale", () => {
    renderItem(
      { id: "cg-1", name: "My Flashcards", updatedAt: fixedDate },
      { locale: "ja", messages: jaMessages },
    );
    // Assert without a CJK literal per the language policy.
    expect(screen.queryByText(/Updated/)).not.toBeInTheDocument();
    expect(screen.getByText(/^2024/)).toBeInTheDocument();
  });

  it("renders a Delete button as a sibling of the name link (not nested inside it)", () => {
    renderItem({ id: "cg-1", name: "My Flashcards", updatedAt: fixedDate });
    const nameLink = screen.getByRole("link", { name: /^My Flashcards/i });
    const deleteBtn = screen.getByRole("button", { name: /delete cardgroup my flashcards/i });
    expect(deleteBtn).toBeInTheDocument();
    expect(nameLink.contains(deleteBtn)).toBe(false);
  });

  it("wraps the list item in a SwipeableRow (data-testid swipeable-row present)", () => {
    renderItem({ id: "cg-1", name: "My Flashcards", updatedAt: fixedDate });
    expect(screen.getByTestId("swipeable-row-container")).toBeInTheDocument();
  });
});
