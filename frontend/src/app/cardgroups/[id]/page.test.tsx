// @vitest-environment node
import { describe, expect, it, vi } from "vitest";

vi.mock("next/navigation", () => ({
  redirect: vi.fn((url: string) => {
    throw new Error(`REDIRECT:${url}`);
  }),
}));

import CardgroupDetailPage from "./page";

function makeParams(id: string) {
  return Promise.resolve({ id });
}

describe("CardgroupDetailPage", () => {
  it("redirects to /cardgroups/:id/edit (canonical management screen)", async () => {
    await expect(CardgroupDetailPage({ params: makeParams("cg-1") })).rejects.toThrow(
      "REDIRECT:/cardgroups/cg-1/edit",
    );
  });
});
