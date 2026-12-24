// @vitest-environment happy-dom
import { act, fireEvent, screen } from "@testing-library/react";
import { createRef } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { renderWithIntl } from "@/test/render-with-intl";
import type { SwipeCardData } from "./swipe-card";
import type { SwipeCardStackHandle } from "./swipe-card-stack";
import { SwipeCardStack } from "./swipe-card-stack";

// Manual settlement makes spring completion deterministic without fake timers.
let pendingFlyOuts: Array<() => void> = [];
function settleFlyOuts() {
  const fns = pendingFlyOuts;
  pendingFlyOuts = [];
  for (const fn of fns) fn();
}

// Simulate the window before the dynamic AnimatedCard chunk loads.
let suppressHandle = false;

// The pointerDown stub alone cannot produce sub-threshold progress changes.
let activeSwipeProgress:
  | ((direction: "left" | "down" | "right" | null, progress: number) => void)
  | null = null;
// Leave the stub unmemoized so its render count tracks stack renders.
let activeCardRenderCount = 0;

beforeEach(() => {
  pendingFlyOuts = [];
  suppressHandle = false;
  activeSwipeProgress = null;
  activeCardRenderCount = 0;
});

// The dynamic import only renders the null fallback in this environment.
vi.mock("./swipe-card", async (importOriginal) => {
  const actual = await importOriginal<typeof import("./swipe-card")>();
  const { useEffect, useImperativeHandle, useRef } = await import("react");
  return {
    ...actual,
    SwipeCard: ({
      card,
      isActive,
      handleRef,
      revealed,
      onReveal,
      onSwipe,
      onSwipeProgress,
    }: {
      card: SwipeCardData;
      isActive: boolean;
      handleRef?: React.RefObject<import("./swipe-card").AnimatedCardHandle | null>;
      revealed?: boolean;
      onReveal?: () => void;
      onSwipe: (card: SwipeCardData, direction: "left" | "down" | "right") => void;
      onSwipeProgress?: (direction: "left" | "down" | "right" | null, progress: number) => void;
    }) => {
      const mountedRef = useRef(false);
      useEffect(() => {
        mountedRef.current = true;
        return () => {
          mountedRef.current = false;
        };
      }, []);
      if (isActive) {
        activeCardRenderCount += 1;
        activeSwipeProgress = onSwipeProgress ?? null;
      }
      useImperativeHandle(
        handleRef,
        () =>
          // The factory type excludes null even though the parent tolerates a missing handle.
          (suppressHandle
            ? null
            : {
                flyOut: (direction: "left" | "down" | "right") => {
                  pendingFlyOuts.push(() => {
                    if (mountedRef.current) onSwipe(card, direction);
                  });
                },
              }) as import("./swipe-card").AnimatedCardHandle,
        [card, onSwipe],
      );
      return (
        <div
          data-testid="swipe-card-stub"
          data-card-id={card.id}
          onPointerDown={() => onSwipeProgress?.("right", 0.5)}
          onPointerUp={() => {
            onSwipeProgress?.(null, 0);
            onSwipe(card, "right");
          }}
        >
          {card.front}
          {revealed && <span>{card.back}</span>}
          {!revealed && (
            <button type="button" data-testid={`reveal-${card.id}`} onClick={onReveal}>
              reveal
            </button>
          )}
        </div>
      );
    },
  };
});

vi.mock("@/lib/use-reduced-motion", () => ({
  useReducedMotion: vi.fn(() => false),
}));

const makeCard = (id: string): SwipeCardData => ({
  id,
  front: `front-${id}`,
  back: `back-${id}`,
  cefrLevel: null,
  cardgroupId: "cg-1",
});

const cardA = makeCard("card-a");
const cardB = makeCard("card-b");

describe("SwipeCardStack — active-card reveal phase", () => {
  it("starts front-only in flip mode, reveals, then resets when the active card changes", () => {
    const onCardSwiped = vi.fn();
    const ref = createRef<SwipeCardStackHandle | null>();

    const { rerender } = renderWithIntl(
      <SwipeCardStack
        cards={[cardA, cardB]}
        displayMode="FLIP_TO_REVEAL"
        onCardSwiped={onCardSwiped}
        ref={ref}
      />,
    );

    expect(screen.getByText(cardA.front)).toBeInTheDocument();
    expect(screen.queryByText(cardA.back)).not.toBeInTheDocument();

    fireEvent.click(screen.getByTestId("reveal-card-a"));
    expect(screen.getByText(cardA.back)).toBeInTheDocument();

    act(() => {
      ref.current?.triggerSwipe("right");
    });
    act(() => {
      settleFlyOuts();
    });
    rerender(
      <SwipeCardStack
        cards={[cardB]}
        displayMode="FLIP_TO_REVEAL"
        onCardSwiped={onCardSwiped}
        ref={ref}
      />,
    );

    expect(screen.getByText(cardB.front)).toBeInTheDocument();
    expect(screen.queryByText(cardB.back)).not.toBeInTheDocument();
  });

  it("starts revealed in always-visible mode", () => {
    renderWithIntl(
      <SwipeCardStack cards={[cardA]} displayMode="ALWAYS_VISIBLE" onCardSwiped={vi.fn()} />,
    );

    expect(screen.getByText(cardA.front)).toBeInTheDocument();
    expect(screen.getByText(cardA.back)).toBeInTheDocument();
  });

  it("announces when the active card is revealed", () => {
    renderWithIntl(
      <SwipeCardStack cards={[cardA]} displayMode="FLIP_TO_REVEAL" onCardSwiped={vi.fn()} />,
    );

    const status = screen.getByRole("status");
    expect(status).toHaveTextContent("");

    fireEvent.click(screen.getByTestId("reveal-card-a"));

    expect(status).toHaveTextContent("Answer shown");
  });

  it("commits a swipe in flip mode even when the active card is not revealed", () => {
    const onCardSwiped = vi.fn();
    const ref = createRef<SwipeCardStackHandle | null>();

    renderWithIntl(
      <SwipeCardStack
        cards={[cardA, cardB]}
        displayMode="FLIP_TO_REVEAL"
        onCardSwiped={onCardSwiped}
        ref={ref}
      />,
    );

    expect(screen.queryByText(cardA.back)).not.toBeInTheDocument();

    act(() => {
      ref.current?.triggerSwipe("right");
    });
    act(() => {
      settleFlyOuts();
    });

    expect(onCardSwiped).toHaveBeenCalledWith(cardA, "right");
  });
});

describe("SwipeCardStack — keydown listener stability (activeCardRef)", () => {
  it("registers the keydown listener exactly once even after activeCard changes via rerender", () => {
    const addSpy = vi.spyOn(window, "addEventListener");
    const removeSpy = vi.spyOn(window, "removeEventListener");

    const onCardSwiped = vi.fn();
    const { rerender, unmount } = renderWithIntl(
      <SwipeCardStack
        cards={[cardA, cardB]}
        displayMode="ALWAYS_VISIBLE"
        onCardSwiped={onCardSwiped}
      />,
    );

    const addedAfterMount = addSpy.mock.calls.filter(([type]) => type === "keydown").length;
    expect(addedAfterMount).toBe(1);

    rerender(
      <SwipeCardStack cards={[cardB]} displayMode="ALWAYS_VISIBLE" onCardSwiped={onCardSwiped} />,
    );

    const addedAfterRerender = addSpy.mock.calls.filter(([type]) => type === "keydown").length;
    const removedAfterRerender = removeSpy.mock.calls.filter(([type]) => type === "keydown").length;
    expect(addedAfterRerender).toBe(1);
    expect(removedAfterRerender).toBe(0);

    unmount();
    addSpy.mockRestore();
    removeSpy.mockRestore();
  });

  it("fires onCardSwiped with the correct card after activeCard advances", () => {
    const onCardSwiped = vi.fn();
    const { rerender } = renderWithIntl(
      <SwipeCardStack
        cards={[cardA, cardB]}
        displayMode="ALWAYS_VISIBLE"
        onCardSwiped={onCardSwiped}
      />,
    );

    fireEvent.keyDown(document, { key: "ArrowLeft" });
    expect(onCardSwiped).not.toHaveBeenCalled();
    act(() => {
      settleFlyOuts();
    });
    expect(onCardSwiped).toHaveBeenCalledTimes(1);
    expect(onCardSwiped).toHaveBeenNthCalledWith(1, cardA, "left");

    rerender(
      <SwipeCardStack cards={[cardB]} displayMode="ALWAYS_VISIBLE" onCardSwiped={onCardSwiped} />,
    );

    fireEvent.keyDown(document, { key: "ArrowLeft" });
    act(() => {
      settleFlyOuts();
    });
    expect(onCardSwiped).toHaveBeenCalledTimes(2);
    expect(onCardSwiped).toHaveBeenNthCalledWith(2, cardB, "left");
  });
});

describe("SwipeCardStack — triggerSwipe via imperative ref", () => {
  it("commits on spring rest, not before: onCardSwiped fires once after settle", () => {
    const onCardSwiped = vi.fn();
    const ref = createRef<SwipeCardStackHandle | null>();

    renderWithIntl(
      <SwipeCardStack
        cards={[cardA, cardB]}
        displayMode="ALWAYS_VISIBLE"
        onCardSwiped={onCardSwiped}
        ref={ref}
      />,
    );

    act(() => {
      ref.current?.triggerSwipe("right");
    });
    expect(onCardSwiped).not.toHaveBeenCalled();

    act(() => {
      settleFlyOuts();
    });
    expect(onCardSwiped).toHaveBeenCalledTimes(1);
    expect(onCardSwiped).toHaveBeenCalledWith(cardA, "right");
  });

  it("commits with the 'right' direction via triggerSwipe", () => {
    const onCardSwiped = vi.fn();
    const ref = createRef<SwipeCardStackHandle | null>();

    renderWithIntl(
      <SwipeCardStack
        cards={[cardA]}
        displayMode="ALWAYS_VISIBLE"
        onCardSwiped={onCardSwiped}
        ref={ref}
      />,
    );

    act(() => {
      ref.current?.triggerSwipe("right");
    });
    act(() => {
      settleFlyOuts();
    });

    expect(onCardSwiped).toHaveBeenCalledTimes(1);
    expect(onCardSwiped).toHaveBeenCalledWith(cardA, "right");
  });

  it("shows overlay at full intensity immediately after triggerSwipe, before the commit settles", () => {
    const onCardSwiped = vi.fn();
    const ref = createRef<SwipeCardStackHandle | null>();

    renderWithIntl(
      <SwipeCardStack
        cards={[cardA]}
        displayMode="ALWAYS_VISIBLE"
        onCardSwiped={onCardSwiped}
        ref={ref}
      />,
    );

    act(() => {
      ref.current?.triggerSwipe("right");
    });

    expect(screen.getByText("Easy")).toBeInTheDocument();
    expect(Number(screen.getByText("Easy").style.opacity)).toBe(1);
    expect(onCardSwiped).not.toHaveBeenCalled();

    act(() => {
      settleFlyOuts();
    });
    expect(onCardSwiped).toHaveBeenCalledTimes(1);
  });

  it("shows overlay with 'Again' label when triggerSwipe('left') is called", () => {
    const onCardSwiped = vi.fn();
    const ref = createRef<SwipeCardStackHandle | null>();

    renderWithIntl(
      <SwipeCardStack
        cards={[cardA]}
        displayMode="ALWAYS_VISIBLE"
        onCardSwiped={onCardSwiped}
        ref={ref}
      />,
    );

    act(() => {
      ref.current?.triggerSwipe("left");
    });

    expect(screen.getByText("Again")).toBeInTheDocument();
    expect(onCardSwiped).not.toHaveBeenCalled();

    act(() => {
      settleFlyOuts();
    });
    expect(onCardSwiped).toHaveBeenCalledWith(cardA, "left");
  });

  it("shows overlay with 'Hard' label when triggerSwipe('down') is called", () => {
    const onCardSwiped = vi.fn();
    const ref = createRef<SwipeCardStackHandle | null>();

    renderWithIntl(
      <SwipeCardStack
        cards={[cardA]}
        displayMode="ALWAYS_VISIBLE"
        onCardSwiped={onCardSwiped}
        ref={ref}
      />,
    );

    act(() => {
      ref.current?.triggerSwipe("down");
    });

    expect(screen.getByText("Hard")).toBeInTheDocument();
    expect(onCardSwiped).not.toHaveBeenCalled();

    act(() => {
      settleFlyOuts();
    });
    expect(onCardSwiped).toHaveBeenCalledWith(cardA, "down");
  });

  it("commits the same card again after the parent re-supplies it", () => {
    const ref = createRef<SwipeCardStackHandle>();
    const onCardSwiped = vi.fn();
    const props = { ref, onCardSwiped, displayMode: "ALWAYS_VISIBLE" } as const;
    const { rerender } = renderWithIntl(<SwipeCardStack {...props} cards={[cardA]} />);

    act(() => ref.current?.triggerSwipe("down"));
    act(settleFlyOuts);
    rerender(<SwipeCardStack {...props} cards={[cardA]} />);
    act(() => ref.current?.triggerSwipe("down"));
    act(settleFlyOuts);

    expect(onCardSwiped).toHaveBeenCalledTimes(2);
  });

  it("commits exactly once when a gesture and a programmatic flyOut hit the same card", () => {
    const onCardSwiped = vi.fn();
    const ref = createRef<SwipeCardStackHandle | null>();

    renderWithIntl(
      <SwipeCardStack
        cards={[cardA]}
        displayMode="ALWAYS_VISIBLE"
        onCardSwiped={onCardSwiped}
        ref={ref}
      />,
    );

    const stub = screen.getByTestId("swipe-card-stub");

    act(() => {
      ref.current?.triggerSwipe("right");
    });
    act(() => {
      fireEvent.pointerUp(stub);
    });

    expect(onCardSwiped).toHaveBeenCalledTimes(1);

    act(() => {
      settleFlyOuts();
    });
    expect(onCardSwiped).toHaveBeenCalledTimes(1);
    expect(onCardSwiped).toHaveBeenCalledWith(cardA, "right");
  });

  it("commits directly when the card handle is null (dynamic chunk not yet attached)", () => {
    suppressHandle = true;
    const onCardSwiped = vi.fn();
    const ref = createRef<SwipeCardStackHandle | null>();

    renderWithIntl(
      <SwipeCardStack
        cards={[cardA]}
        displayMode="ALWAYS_VISIBLE"
        onCardSwiped={onCardSwiped}
        ref={ref}
      />,
    );

    act(() => {
      ref.current?.triggerSwipe("right");
    });

    expect(onCardSwiped).toHaveBeenCalledTimes(1);
    expect(onCardSwiped).toHaveBeenCalledWith(cardA, "right");
    expect(pendingFlyOuts).toHaveLength(0);

    act(() => {
      settleFlyOuts();
    });
    expect(onCardSwiped).toHaveBeenCalledTimes(1);
  });
});

describe("SwipeCardStack — gesture-driven overlay via SwipeCard callbacks", () => {
  it("shows the overlay when onSwipeProgress fires right/0.5 (pointer-down), hides it when progress resets", () => {
    const onCardSwiped = vi.fn();

    renderWithIntl(
      <SwipeCardStack cards={[cardA]} displayMode="ALWAYS_VISIBLE" onCardSwiped={onCardSwiped} />,
    );

    const stub = screen.getByTestId("swipe-card-stub");

    act(() => {
      fireEvent.pointerDown(stub);
    });

    expect(screen.getByText("Easy")).toBeInTheDocument();

    act(() => {
      fireEvent.pointerUp(stub);
    });

    expect(screen.queryByText("Easy")).not.toBeInTheDocument();
    expect(onCardSwiped).toHaveBeenCalledTimes(1);
    expect(onCardSwiped).toHaveBeenCalledWith(cardA, "right");
  });
});

describe("SwipeCardStack — triggerSwipe with reduced motion", () => {
  beforeEach(async () => {
    const mod = await import("@/lib/use-reduced-motion");
    vi.mocked(mod.useReducedMotion).mockReturnValue(true);
  });
  afterEach(async () => {
    const mod = await import("@/lib/use-reduced-motion");
    vi.mocked(mod.useReducedMotion).mockReturnValue(false);
  });

  it("fires onCardSwiped synchronously and does not invoke flyOut when reduced motion is active", () => {
    const onCardSwiped = vi.fn();
    const ref = createRef<SwipeCardStackHandle | null>();

    renderWithIntl(
      <SwipeCardStack
        cards={[cardA]}
        displayMode="ALWAYS_VISIBLE"
        onCardSwiped={onCardSwiped}
        ref={ref}
      />,
    );

    act(() => {
      ref.current?.triggerSwipe("left");
    });

    expect(onCardSwiped).toHaveBeenCalledTimes(1);
    expect(onCardSwiped).toHaveBeenCalledWith(cardA, "left");
    expect(pendingFlyOuts).toHaveLength(0);

    act(() => {
      settleFlyOuts();
    });
    expect(onCardSwiped).toHaveBeenCalledTimes(1);
  });
});

describe("SwipeCardStack — keyboard triggers all three directions", () => {
  it.each([
    ["ArrowLeft", "left"],
    ["ArrowRight", "right"],
    ["ArrowDown", "down"],
  ] as const)(
    "commits onCardSwiped with direction '%s' → '%s' on spring rest after the key is pressed",
    (key, expectedDirection) => {
      const onCardSwiped = vi.fn();

      renderWithIntl(
        <SwipeCardStack cards={[cardA]} displayMode="ALWAYS_VISIBLE" onCardSwiped={onCardSwiped} />,
      );

      fireEvent.keyDown(document, { key });
      expect(onCardSwiped).not.toHaveBeenCalled();
      act(() => {
        settleFlyOuts();
      });

      expect(onCardSwiped).toHaveBeenCalledTimes(1);
      expect(onCardSwiped).toHaveBeenCalledWith(cardA, expectedDirection);
    },
  );
});

describe("SwipeCardStack — ignores auto-repeat keydown", () => {
  it.each([
    ["ArrowLeft", "left"],
    ["ArrowRight", "right"],
    ["ArrowDown", "down"],
  ] as const)(
    "emits no rating for a repeat '%s' keydown, but still rates on a normal press",
    (key, expectedDirection) => {
      const onCardSwiped = vi.fn();

      renderWithIntl(
        <SwipeCardStack cards={[cardA]} displayMode="ALWAYS_VISIBLE" onCardSwiped={onCardSwiped} />,
      );

      fireEvent.keyDown(document, { key, repeat: true });
      fireEvent.keyDown(document, { key, repeat: true });
      expect(pendingFlyOuts).toHaveLength(0);
      act(() => {
        settleFlyOuts();
      });
      expect(onCardSwiped).not.toHaveBeenCalled();

      fireEvent.keyDown(document, { key });
      act(() => {
        settleFlyOuts();
      });
      expect(onCardSwiped).toHaveBeenCalledTimes(1);
      expect(onCardSwiped).toHaveBeenCalledWith(cardA, expectedDirection);
    },
  );
});

describe("SwipeCardStack — overlay state resets on active card change", () => {
  it("clears swipeDirection and swipeProgress when active card advances", () => {
    const onCardSwiped = vi.fn();
    const ref = createRef<SwipeCardStackHandle | null>();

    const { rerender } = renderWithIntl(
      <SwipeCardStack
        cards={[cardA, cardB]}
        displayMode="ALWAYS_VISIBLE"
        onCardSwiped={onCardSwiped}
        ref={ref}
      />,
    );

    act(() => {
      ref.current?.triggerSwipe("right");
    });
    expect(screen.getByText("Easy")).toBeInTheDocument();

    act(() => {
      settleFlyOuts();
    });

    act(() => {
      rerender(
        <SwipeCardStack
          cards={[cardB]}
          displayMode="ALWAYS_VISIBLE"
          onCardSwiped={onCardSwiped}
          ref={ref}
        />,
      );
    });

    expect(screen.queryByText("Easy")).not.toBeInTheDocument();
    expect(screen.queryByText("Again")).not.toBeInTheDocument();
    expect(screen.queryByText("Hard")).not.toBeInTheDocument();
  });
});

describe("SwipeCardStack — quantizes sub-threshold drag-progress state", () => {
  it("skips the state update (and the card re-render) on a sub-threshold, same-direction delta", () => {
    renderWithIntl(
      <SwipeCardStack cards={[cardA]} displayMode="ALWAYS_VISIBLE" onCardSwiped={vi.fn()} />,
    );

    act(() => {
      activeSwipeProgress?.("right", 0.1);
    });
    expect(screen.getByText("Easy")).toBeInTheDocument();
    const afterFirst = activeCardRenderCount;

    act(() => {
      activeSwipeProgress?.("right", 0.12);
    });
    expect(activeCardRenderCount).toBe(afterFirst);

    act(() => {
      activeSwipeProgress?.("right", 0.22);
    });
    expect(activeCardRenderCount).toBeGreaterThan(afterFirst);
  });

  it("always propagates a direction change even when the progress delta is sub-threshold", () => {
    renderWithIntl(
      <SwipeCardStack cards={[cardA]} displayMode="ALWAYS_VISIBLE" onCardSwiped={vi.fn()} />,
    );

    act(() => {
      activeSwipeProgress?.("right", 0.3);
    });
    expect(screen.getByText("Easy")).toBeInTheDocument();
    const before = activeCardRenderCount;

    act(() => {
      activeSwipeProgress?.("left", 0.31);
    });
    expect(activeCardRenderCount).toBeGreaterThan(before);
    expect(screen.getByText("Again")).toBeInTheDocument();
    expect(screen.queryByText("Easy")).not.toBeInTheDocument();
  });

  it("always propagates the release frame (null, 0) from a sub-threshold position", () => {
    renderWithIntl(
      <SwipeCardStack cards={[cardA]} displayMode="ALWAYS_VISIBLE" onCardSwiped={vi.fn()} />,
    );

    act(() => {
      activeSwipeProgress?.("right", 0.02);
    });
    expect(screen.getByText("Easy")).toBeInTheDocument();

    act(() => {
      activeSwipeProgress?.(null, 0);
    });
    expect(screen.queryByText("Easy")).not.toBeInTheDocument();
  });
});
