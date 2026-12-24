// @vitest-environment happy-dom
import { act, renderHook } from "@testing-library/react";
import fc from "fast-check";
import { afterEach, describe, expect, it, vi } from "vitest";
import { useDebouncedSearch } from "./use-debounced-search";

describe("useDebouncedSearch", () => {
  afterEach(() => {
    vi.useRealTimers();
  });

  it("input is the last value set and query follows the debounce model for any sequence of input, advance and clear (property)", () => {
    type Op =
      { kind: "input"; value: string } | { kind: "advance"; ms: number } | { kind: "clear" };
    const opArb: fc.Arbitrary<Op> = fc.oneof(
      fc.record({
        kind: fc.constant("input" as const),
        value: fc.constantFrom("", " ", "a", " a ", "ab"),
      }),
      fc.record({
        kind: fc.constant("advance" as const),
        ms: fc.constantFrom(0, 1, 199, 200, 299, 300, 301),
      }),
      fc.record({ kind: fc.constant("clear" as const) }),
    );
    const opsArb = fc.array(opArb, { maxLength: 12 });
    const delayArb = fc.constantFrom(undefined, 500);
    const input = (value: string) => ({ kind: "input" as const, value });
    const advance = (ms: number) => ({ kind: "advance" as const, ms });
    const examples: [Op[], number | undefined][] = [
      [[input("a"), advance(299), advance(1)], undefined],
      [[input(" a "), advance(300), advance(199), advance(1)], 500],
    ];

    vi.useFakeTimers();
    fc.assert(
      fc.property(opsArb, delayArb, (ops, delayMs) => {
        const { result, unmount } = renderHook(() =>
          useDebouncedSearch(delayMs === undefined ? undefined : { delayMs }),
        );
        const delay = delayMs ?? 300;
        let now = 0;
        let input = "";
        let changedAt = 0;
        let query: string | null = null;
        try {
          for (const op of ops) {
            switch (op.kind) {
              case "input":
                act(() => result.current.setInput(op.value));
                if (op.value !== input) {
                  input = op.value;
                  changedAt = now;
                }
                break;
              case "advance":
                act(() => {
                  vi.advanceTimersByTime(op.ms);
                });
                now += op.ms;
                if (now - changedAt >= delay) query = input.trim() === "" ? null : input.trim();
                break;
              case "clear":
                act(() => result.current.clear());
                if (input !== "") {
                  input = "";
                  changedAt = now;
                }
                query = null;
                break;
            }
            expect(result.current.input).toBe(input);
            expect(result.current.query).toBe(query);
          }
        } finally {
          unmount();
          expect(vi.getTimerCount()).toBe(0);
        }
      }),
      { examples },
    );
  });

  describe("initial state", () => {
    it("returns empty input and null query", () => {
      const { result } = renderHook(() => useDebouncedSearch());

      expect(result.current.input).toBe("");
      expect(result.current.query).toBeNull();
    });
  });
});
