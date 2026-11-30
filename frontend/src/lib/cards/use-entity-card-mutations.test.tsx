// @vitest-environment happy-dom
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { InMemoryCache } from "@apollo/client";
import { MockedProvider } from "@apollo/client/testing/react";
import { act, renderHook } from "@testing-library/react";
import { NextIntlClientProvider } from "next-intl";
import type { ReactNode } from "react";
import { describe, expect, it, vi } from "vitest";
import { cardsDefaultVars } from "@/app/cardgroups/[id]/edit/cards/queries";
import { useCardMutations } from "@/app/cardgroups/[id]/edit/cards/use-card-mutations";
import { DeleteCardDocument } from "@/generated/graphql";
import { UndoDeleteProvider, useUndoDelete } from "@/lib/undo-delete";
import enMessages from "../../../messages/en.json";

vi.mock("next/navigation", () => ({ usePathname: () => "/test" }));
vi.mock("sonner", () => ({ toast: vi.fn() }));

describe("useEntityCardMutations", () => {
  // Typed GraphQL errors can fail these mutations. See the optimistic response
  // guidance in .claude/rules/pagination.md.
  it.each(["use-entity-card-mutations.ts", "use-entity-card-add.ts"])(
    "does not pass optimisticResponse as a mutation option in %s (static-source guard)",
    (file) => {
      const src = readFileSync(join(process.cwd(), "src/lib/cards", file), "utf8");
      expect(src).not.toMatch(/optimisticResponse\s*:/);
    },
  );

  it("uses per-row cache helpers in deleteRow (static-source guard)", () => {
    const src = readFileSync(
      join(process.cwd(), "src/lib/cards/use-entity-card-mutations.ts"),
      "utf8",
    );
    const deleteRow = src.match(/const deleteRow\s*=[\s\S]*?(?=const deleteCards\s*=)/)?.[0];

    expect(deleteRow).toMatch(/\btakeConnectionEdge\s*\(/);
    expect(deleteRow).toMatch(/\breinsertConnectionEdge\s*\(/);
    expect(deleteRow).not.toMatch(/\bsnapshot\b|\bwriteQuery\s*\(/);
  });

  it("schedules a delete from a cold connection without changing the cache", async () => {
    const cache = new InMemoryCache();
    const cardId = "card-1";
    const cardgroupId = "cardgroup-1";
    const queryVariables = cardsDefaultVars(cardgroupId);
    const deleteResult = vi.fn(() => ({ data: { deleteCard: true } }));
    const mocks = [
      { request: { query: DeleteCardDocument, variables: { id: cardId } }, result: deleteResult },
    ];

    function wrapper({ children }: { children: ReactNode }) {
      return (
        <NextIntlClientProvider locale="en" messages={enMessages} timeZone="UTC">
          <MockedProvider cache={cache} mocks={mocks}>
            <UndoDeleteProvider>{children}</UndoDeleteProvider>
          </MockedProvider>
        </NextIntlClientProvider>
      );
    }

    const { result } = renderHook(
      () => ({
        ...useCardMutations({ cardgroupId, queryVariables }),
        ...useUndoDelete(),
      }),
      { wrapper },
    );
    const beforeDelete = cache.extract();

    act(() => result.current.deleteRow(cardId, "Card deleted"));

    expect(result.current.pendingCount()).toBe(1);
    expect(cache.extract()).toEqual(beforeDelete);
    expect(deleteResult).not.toHaveBeenCalled();

    await act(() => result.current.flushPendingDeletes());

    expect(deleteResult).toHaveBeenCalledOnce();
    expect(result.current.deleteRowError).toBeNull();
  });
});
