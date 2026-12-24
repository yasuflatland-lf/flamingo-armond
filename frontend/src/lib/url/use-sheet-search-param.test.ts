// @vitest-environment happy-dom
import { act, renderHook } from "@testing-library/react";
import fc from "fast-check";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { useSheetSearchParam } from "./use-sheet-search-param";

const mockPush = vi.fn();
const mockReplace = vi.fn();
const mockRefresh = vi.fn();

let mockPathname = "/admin/roles";
let mockSearchParamsValue = "";

vi.mock("next/navigation", () => ({
  usePathname: () => mockPathname,
  useRouter: () => ({
    push: mockPush,
    refresh: mockRefresh,
    replace: mockReplace,
  }),
  useSearchParams: () => new URLSearchParams(mockSearchParamsValue),
}));

const key = fc
  .string({ unit: "grapheme", minLength: 1 })
  .filter((k) => k !== "new" && k !== "edit");
const others = fc.array(fc.tuple(key, fc.string({ unit: "grapheme" })), { maxLength: 5 });
const editId = fc.string({ unit: "grapheme", minLength: 1 });
const next = fc.oneof(
  fc.constant({ mode: "new" } as const),
  editId.map((id) => ({ mode: "edit", id }) as const),
);
const currentSheet = fc.constantFrom("", "new=true", "edit=old-id", "new=true&edit=old-id");

function renderSheet(search: string) {
  mockPush.mockReset();
  mockReplace.mockReset();
  mockRefresh.mockReset();
  mockSearchParamsValue = search;
  return renderHook(() => useSheetSearchParam());
}

describe("useSheetSearchParam", () => {
  beforeEach(() => {
    mockPush.mockReset();
    mockReplace.mockReset();
    mockRefresh.mockReset();
    mockPathname = "/admin/roles";
    mockSearchParamsValue = "";
  });

  it("reads new only for new=true, then edit for a non-empty edit value, else closed (property)", () => {
    fc.assert(
      fc.property(
        others,
        fc.option(fc.constantFrom("true", "false", "TRUE", "1", ""), { nil: undefined }),
        fc.option(editId, { nil: undefined }),
        (params, newValue, editValue) => {
          const search = new URLSearchParams(params);
          if (newValue !== undefined) search.append("new", newValue);
          if (editValue !== undefined) search.append("edit", editValue);
          const { result, unmount } = renderSheet(search.toString());
          try {
            if (newValue === "true") {
              expect(result.current.state).toEqual({ mode: "new" });
            } else if (editValue !== undefined) {
              expect(result.current.state).toEqual({ mode: "edit", id: editValue });
            } else {
              expect(result.current.state).toEqual({ mode: "closed" });
            }
          } finally {
            unmount();
          }
        },
      ),
    );
  });

  it("open(next) pushes a URL that reads back as next and keeps every other param in order (property)", () => {
    fc.assert(
      fc.property(others, currentSheet, next, (params, sheet, nextState) => {
        const search = [new URLSearchParams(params).toString(), sheet].filter(Boolean).join("&");
        const { result, rerender, unmount } = renderSheet(search);
        try {
          act(() => result.current.open(nextState));
          expect(mockPush).toHaveBeenCalledTimes(1);
          const href = mockPush.mock.calls[0]?.[0];
          expect(mockPush).toHaveBeenCalledWith(href, { scroll: false });
          const url = new URL(href, "http://localhost");
          expect(url.pathname).toBe("/admin/roles");
          mockSearchParamsValue = url.search;
          rerender();
          expect(result.current.state).toEqual(nextState);
          url.searchParams.delete("new");
          url.searchParams.delete("edit");
          expect([...url.searchParams]).toEqual([...new URLSearchParams(params)]);
        } finally {
          unmount();
        }
      }),
    );
  });

  it("close() replaces the URL with the other params only (property)", () => {
    fc.assert(
      fc.property(others, currentSheet, (params, sheet) => {
        const search = [new URLSearchParams(params).toString(), sheet].filter(Boolean).join("&");
        const { result, unmount } = renderSheet(search);
        try {
          act(() => result.current.close());
          expect(mockReplace).toHaveBeenCalledTimes(1);
          const href = mockReplace.mock.calls[0]?.[0];
          expect(mockReplace).toHaveBeenCalledWith(href, { scroll: false });
          expect(mockRefresh).not.toHaveBeenCalled();
          const url = new URL(href, "http://localhost");
          expect(url.searchParams.has("new")).toBe(false);
          expect(url.searchParams.has("edit")).toBe(false);
          expect([...url.searchParams]).toEqual([...new URLSearchParams(params)]);
        } finally {
          unmount();
        }
      }),
    );
  });

  it("can refresh after closing when requested", () => {
    mockPathname = "/admin/users";
    mockSearchParamsValue = "edit=user-1";
    const { result } = renderHook(() => useSheetSearchParam());

    act(() => result.current.close({ refresh: true }));

    expect(mockReplace).toHaveBeenCalledTimes(1);
    expect(mockReplace).toHaveBeenCalledWith("/admin/users", { scroll: false });
    expect(mockRefresh).toHaveBeenCalledTimes(1);
  });

  it("returns closed and warns when ?edit= has an empty value", () => {
    const warnSpy = vi.spyOn(console, "warn").mockImplementation(() => {});
    mockSearchParamsValue = "edit=";

    const { result } = renderHook(() => useSheetSearchParam());

    expect(result.current.state).toEqual({ mode: "closed" });
    expect(warnSpy).toHaveBeenCalledWith("[useSheetSearchParam] ignoring empty ?edit= value");
    warnSpy.mockRestore();
  });

  it("throws when open() is called with an empty edit id", () => {
    mockSearchParamsValue = "";
    const { result } = renderHook(() => useSheetSearchParam());

    expect(() => act(() => result.current.open({ mode: "edit", id: "" }))).toThrowError(
      /requires a non-empty id/,
    );
    expect(mockPush).not.toHaveBeenCalled();
  });
});
