// @vitest-environment happy-dom
import { act, renderHook } from "@testing-library/react";
import { NextIntlClientProvider } from "next-intl";
import type { ReactNode } from "react";
import { describe, expect, it, vi } from "vitest";
import en from "../../../messages/en.json";
import { type ImportMasterOutcome, useImportMaster } from "./use-import-master";
import { useImportMasterAction } from "./use-import-master-action";

vi.mock("./use-import-master");

const messages = { notFound: "Deck unavailable", rejected: "Import failed" };
const success = { status: "success", cardgroupId: "copy", cardgroupName: "My deck" } as const;

function renderAction(blocked = false) {
  const importMasterCardgroup = vi.fn<(id: string) => Promise<ImportMasterOutcome>>();
  vi.mocked(useImportMaster).mockReturnValue({ importMasterCardgroup, loading: false });
  const onSuccess = vi.fn();
  const { result } = renderHook(() => useImportMasterAction({ blocked, messages, onSuccess }), {
    wrapper: ({ children }: { children: ReactNode }) => (
      <NextIntlClientProvider locale="en" messages={en} timeZone="UTC">
        {children}
      </NextIntlClientProvider>
    ),
  });
  return { result, importMasterCardgroup, onSuccess };
}

describe("useImportMasterAction", () => {
  it("imports only the first master when two starts occur in the same tick", async () => {
    const { result, importMasterCardgroup, onSuccess } = renderAction();
    importMasterCardgroup.mockResolvedValue(success);
    await act(async () => {
      await Promise.all([result.current.start("first"), result.current.start("second")]);
    });
    expect(importMasterCardgroup).toHaveBeenCalledExactlyOnceWith("first");
    expect(onSuccess).toHaveBeenCalledExactlyOnceWith(success);
    expect(result.current.importingId).toBe("first");
  });

  it.each([
    ["not_found", messages.notFound],
    ["rejected", messages.rejected],
  ] as const)("shows caller copy for %s and allows a retry", async (status, expected) => {
    const { result, importMasterCardgroup } = renderAction();
    importMasterCardgroup.mockResolvedValueOnce({ status }).mockResolvedValueOnce(success);
    await act(() => result.current.start("master"));
    expect(result.current.error).toBe(expected);
    expect(result.current.importingId).toBeNull();
    await act(() => result.current.start("master"));
    expect(result.current.error).toBeNull();
    expect(result.current.importingId).toBe("master");
  });

  it("formats the quota banner with the limit and current count", async () => {
    const { result, importMasterCardgroup } = renderAction();
    importMasterCardgroup.mockResolvedValue({ status: "limit_reached", limit: 5, current: 7 });
    await act(() => result.current.start("master"));
    expect(result.current.error).toBe(
      en.Cardgroups.limitReached.replace("{limit}", "5").replace("{current}", "7"),
    );
    expect(result.current.importingId).toBeNull();
    act(() => result.current.clearErrors());
    expect(result.current.error).toBeNull();
  });

  it.each(["unauthenticated", "forbidden"] as const)(
    "exposes and clears the %s sign-in prompt",
    async (kind) => {
      const { result, importMasterCardgroup } = renderAction();
      importMasterCardgroup.mockResolvedValue({ status: "auth", kind });
      await act(() => result.current.start("master"));
      expect(result.current.authError).toBe(kind);
      expect(result.current.error).toBeNull();
      expect(result.current.importingId).toBeNull();
      act(() => result.current.clearErrors());
      expect(result.current.authError).toBeNull();
    },
  );

  it("ignores a start while blocked", async () => {
    const { result, importMasterCardgroup, onSuccess } = renderAction(true);
    await act(() => result.current.start("master"));
    expect(importMasterCardgroup).not.toHaveBeenCalled();
    expect(onSuccess).not.toHaveBeenCalled();
    expect(result.current.importingId).toBeNull();
  });
});
