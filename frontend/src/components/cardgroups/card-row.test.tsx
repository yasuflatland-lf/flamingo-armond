// @vitest-environment happy-dom
import { screen } from "@testing-library/react";
import { createRef } from "react";
import { describe, expect, it, vi } from "vitest";
import type { SwipeableRowHandle } from "@/components/cardgroups/swipeable-row";
import { renderWithIntl } from "@/test/render-with-intl";

// Mock SwipeableRow to avoid gesture library dependencies.
vi.mock("@/components/cardgroups/swipeable-row", async () => {
  const { forwardRef } = await import("react");
  return {
    SwipeableRow: forwardRef(function SwipeableRowMock(
      {
        children,
        disabled,
      }: {
        children: React.ReactNode;
        disabled?: boolean;
        onDelete: () => void;
        ariaLabel: string | null;
      },
      _ref: React.Ref<{ close(): void }>,
    ) {
      return (
        <div data-testid="swipeable-row-mock" data-disabled={disabled ? "true" : "false"}>
          {children}
        </div>
      );
    }),
  };
});

import { CardRow } from "./card-row";

const CARD = { id: "c-1", front: "Hello", back: "Hola" };

function renderCardRow() {
  const rowRef = createRef<SwipeableRowHandle | null>();
  renderWithIntl(
    <CardRow
      card={CARD}
      rowRef={rowRef}
      selected={false}
      disabled={true}
      onSelectToggle={vi.fn()}
      onEdit={vi.fn()}
      onDelete={vi.fn()}
    />,
  );
}

describe("<CardRow>", () => {
  it("passes disabled=true to SwipeableRow when selection mode is active", () => {
    renderCardRow();

    expect(screen.getByTestId("swipeable-row-mock")).toHaveAttribute("data-disabled", "true");
  });
});
