// @vitest-environment happy-dom
import { act, renderHook } from "@testing-library/react";
import { createElement } from "react";
import { renderToString } from "react-dom/server";
import { afterEach, describe, expect, it, vi } from "vitest";
import { useReducedMotion } from "./use-reduced-motion";

function stubMatchMedia(reducedMotion: boolean) {
  const addEventListener = vi.fn();
  const removeEventListener = vi.fn();
  Object.defineProperty(window, "matchMedia", {
    writable: true,
    configurable: true,
    value: vi.fn().mockImplementation((query: string) => ({
      matches: query.includes("prefers-reduced-motion") ? reducedMotion : false,
      media: query,
      onchange: null,
      addEventListener,
      removeEventListener,
      addListener: vi.fn(),
      removeListener: vi.fn(),
      dispatchEvent: vi.fn(),
    })),
  });

  return { addEventListener, removeEventListener };
}

afterEach(() => {
  vi.restoreAllMocks();
});

function ReducedMotionStatus() {
  return createElement("span", null, String(useReducedMotion()));
}

describe("useReducedMotion", () => {
  it("returns false when prefers-reduced-motion does not match", () => {
    stubMatchMedia(false);
    const { result } = renderHook(() => useReducedMotion());
    expect(result.current).toBe(false);
  });

  it("returns true when prefers-reduced-motion: reduce is active", () => {
    stubMatchMedia(true);
    const { result } = renderHook(() => useReducedMotion());
    expect(result.current).toBe(true);
  });

  it("updates reactively when the media query changes", async () => {
    let capturedListener: (() => void) | null = null;
    let currentMatches = false;

    Object.defineProperty(window, "matchMedia", {
      writable: true,
      configurable: true,
      value: vi.fn().mockImplementation((query: string) => ({
        get matches() {
          return query.includes("prefers-reduced-motion") ? currentMatches : false;
        },
        media: query,
        onchange: null,
        addEventListener: (_event: string, handler: () => void) => {
          if (query.includes("prefers-reduced-motion")) {
            capturedListener = handler;
          }
        },
        removeEventListener: vi.fn(),
        addListener: vi.fn(),
        removeListener: vi.fn(),
        dispatchEvent: vi.fn(),
      })),
    });

    const { result } = renderHook(() => useReducedMotion());
    expect(result.current).toBe(false);

    act(() => {
      currentMatches = true;
      capturedListener?.();
    });

    expect(result.current).toBe(true);
  });

  it("removes the listener on unmount", () => {
    const { addEventListener, removeEventListener } = stubMatchMedia(false);
    const { unmount } = renderHook(() => useReducedMotion());

    expect(addEventListener).toHaveBeenCalledWith("change", expect.any(Function));
    const listener = addEventListener.mock.calls[0]?.[1];
    expect(removeEventListener).not.toHaveBeenCalled();

    unmount();

    expect(removeEventListener).toHaveBeenCalledExactlyOnceWith("change", listener);
  });

  it("server render returns false even when the browser value is true", () => {
    stubMatchMedia(true);

    const { result } = renderHook(() => useReducedMotion());
    expect(result.current).toBe(true);

    expect(renderToString(createElement(ReducedMotionStatus))).toBe("<span>false</span>");
  });
});
