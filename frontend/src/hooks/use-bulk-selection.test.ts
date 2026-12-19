// @vitest-environment happy-dom
import { act, renderHook } from "@testing-library/react";
import fc from "fast-check";
import { describe, expect, it } from "vitest";
import { useBulkSelection } from "./use-bulk-selection";

describe("useBulkSelection", () => {
  it("behaves like a plain Set under any sequence of toggles and clears (property)", () => {
    const ids = ["a", "b", "c"];
    const operations = fc.array(fc.constantFrom(...ids, "clear"), { maxLength: 12 });
    fc.assert(
      fc.property(operations, (steps) => {
        const { result, unmount } = renderHook(() => useBulkSelection());
        const expected = new Set<string>();
        function checkSelection() {
          expect(result.current.selectedIds).toEqual(expected);
          expect(result.current.count).toBe(expected.size);
          for (const id of ids) {
            expect(result.current.isSelected(id)).toBe(expected.has(id));
          }
        }

        try {
          checkSelection();
          for (const step of steps) {
            if (step === "clear") {
              act(() => result.current.clearSelection());
              expected.clear();
            } else {
              act(() => result.current.toggleSelected(step));
              if (!expected.delete(step)) expected.add(step);
            }
            checkSelection();
          }
        } finally {
          unmount();
        }
      }),
    );
  });

  it("applies every toggle batched into one update", () => {
    const { result } = renderHook(() => useBulkSelection());
    act(() => {
      result.current.toggleSelected("a");
      result.current.toggleSelected("b");
    });
    expect(result.current.selectedIds).toEqual(new Set(["a", "b"]));
  });

  it("does not mutate the Set it returned earlier", () => {
    const { result } = renderHook(() => useBulkSelection());
    const initial = result.current.selectedIds;
    act(() => result.current.toggleSelected("a"));
    expect(initial).toEqual(new Set());
  });

  it("keeps toggleSelected and clearSelection stable across updates", () => {
    const { result } = renderHook(() => useBulkSelection());
    const { toggleSelected, clearSelection } = result.current;
    act(() => toggleSelected("a"));
    expect(result.current.toggleSelected).toBe(toggleSelected);
    expect(result.current.clearSelection).toBe(clearSelection);
    act(() => clearSelection());
    expect(result.current.toggleSelected).toBe(toggleSelected);
    expect(result.current.clearSelection).toBe(clearSelection);
  });
});
