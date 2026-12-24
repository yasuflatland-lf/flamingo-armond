// @vitest-environment happy-dom

import { act, renderHook } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { IntlWrapper } from "@/test/render-with-intl";
import enMessages from "../../../messages/en.json";
import { useSheetForm } from "./use-sheet-form";

describe("useSheetForm", () => {
  it("calls onSuccess and leaves validationError null on a success outcome", async () => {
    const onSuccess = vi.fn();
    const { result } = renderHook(() => useSheetForm(onSuccess), { wrapper: IntlWrapper });
    await act(async () => {
      await result.current.run(() => Promise.resolve({ status: "success" as const }));
    });
    expect(onSuccess).toHaveBeenCalledOnce();
    expect(result.current.validationError).toBeNull();
  });

  it("stores the field error on a validation outcome and does not call onSuccess", async () => {
    const onSuccess = vi.fn();
    const { result } = renderHook(() => useSheetForm(onSuccess), { wrapper: IntlWrapper });
    await act(async () => {
      await result.current.run(() =>
        Promise.resolve({ status: "validation" as const, field: "front", message: "too long" }),
      );
    });
    expect(onSuccess).not.toHaveBeenCalled();
    expect(result.current.validationError).toEqual({
      field: "front",
      message: enMessages.Validation.rejected,
    });
    expect(result.current.validationError?.message).not.toBe("too long");
  });

  it("returns a non-routed outcome untouched (caller handles extra variants)", async () => {
    const { result } = renderHook(() => useSheetForm(vi.fn()), { wrapper: IntlWrapper });
    let returned: { status: string } | undefined;
    await act(async () => {
      returned = await result.current.run(() => Promise.resolve({ status: "unexpected" as const }));
    });
    expect(returned).toEqual({ status: "unexpected" });
    expect(result.current.validationError).toBeNull();
  });

  it("clears a prior validationError at the start of the next run", async () => {
    const { result } = renderHook(() => useSheetForm(vi.fn()), { wrapper: IntlWrapper });
    act(() => result.current.setValidationError({ field: "front", message: "stale" }));
    expect(result.current.validationError).not.toBeNull();
    await act(async () => {
      await result.current.run(() => Promise.resolve({ status: "rejected" as const }));
    });
    expect(result.current.validationError).toBeNull();
  });
});
