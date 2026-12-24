// @vitest-environment node
import { describe, expect, it, vi } from "vitest";

vi.mock("next/navigation", () => ({
  redirect: vi.fn((url: string) => {
    throw new Error(`REDIRECT:${url}`);
  }),
}));

import CardsPage from "./page";

describe("CardsPage (RSC)", () => {
  it("redirects to /cardgroups/:id/edit (canonical management screen)", async () => {
    await expect(CardsPage({ params: Promise.resolve({ id: "cg-1" }) })).rejects.toThrow(
      "REDIRECT:/cardgroups/cg-1/edit",
    );
  });
});
