// @vitest-environment happy-dom
import { fireEvent, screen, waitFor } from "@testing-library/react";
import fc from "fast-check";
import { type ComponentProps, useLayoutEffect, useState } from "react";
import { afterEach, beforeAll, beforeEach, expect, it, vi } from "vitest";
import { renderWithIntl } from "@/test/render-with-intl";
import type { SwipeCardData } from "./swipe-card";
import { SwipeSession } from "./swipe-session";
import { hasCards, type LearnDisplayMode, RATING_META, type RatingTone } from "./types";

let AnimatedCard: typeof import("./animated-card").AnimatedCard;
beforeAll(async () => {
  AnimatedCard = (await import("./animated-card")).AnimatedCard;
});

vi.mock("next/dynamic", () => ({
  default: () => (props: ComponentProps<typeof AnimatedCard>) => <AnimatedCard {...props} />,
}));

let reducedMotion = false;
beforeEach(() => {
  reducedMotion = false;
  vi.stubGlobal("innerWidth", 1024);
  vi.stubGlobal("innerHeight", 768);
  vi.stubGlobal("matchMedia", (query: string) => ({
    matches: reducedMotion && query.includes("prefers-reduced-motion"),
    addEventListener: vi.fn(),
    removeEventListener: vi.fn(),
  }));
});
afterEach(() => {
  vi.unstubAllGlobals();
});

function makeCards(count: number): SwipeCardData[] {
  return Array.from("abcde".slice(0, count), (id) => ({
    id,
    front: `front-${id}`,
    back: `back-${id}`,
    cefrLevel: null,
    userCardState: { due: "2026-01-01", state: 0 },
    cardgroupId: "cg-1",
  }));
}

function requeue(queue: SwipeCardData[], id: string, tone: RatingTone, offset: number) {
  const remaining = queue.filter((card) => card.id !== id);
  const rated = queue.find((card) => card.id === id);
  if (rated && tone !== "easy") remaining.splice(Math.min(offset, remaining.length), 0, rated);
  return remaining;
}

type HarnessProps = {
  count: number;
  offset: number;
  displayMode: LearnDisplayMode;
  log: string[];
  onLayout?: () => void;
};

function Harness({ count, offset, displayMode, log, onLayout }: HarnessProps) {
  const [queue, setQueue] = useState(() => makeCards(count));
  useLayoutEffect(() => {
    onLayout?.();
  });
  if (!hasCards(queue)) return <div data-testid="done" />;
  return (
    <SwipeSession
      cards={queue}
      displayMode={displayMode}
      onCardSwiped={({ id }, direction) => {
        log.push(`${id}:${direction}`);
        setQueue((current) => requeue(current, id, RATING_META[direction].tone, offset));
      }}
    />
  );
}

function start(count: number, offset = 5, displayMode: LearnDisplayMode = "ALWAYS_VISIBLE") {
  const log: string[] = [];
  const { unmount } = renderWithIntl(
    <Harness count={count} offset={offset} displayMode={displayMode} log={log} />,
  );
  async function rate(name: Rating) {
    const expected = log.length + 1;
    const outgoing = screen.getAllByTestId("swipe-card")[0];
    clickRating(name);
    await waitFor(() => {
      expect(log).toHaveLength(expected);
      expect(outgoing).not.toBeInTheDocument();
    });
  }
  return { log, rate, unmount };
}

const directions = { Again: "left", Hard: "down", Easy: "right" } as const;
type Rating = keyof typeof directions;

function clickRating(name: Rating) {
  fireEvent.click(screen.getByRole("button", { name: `Rate as ${name}` }));
}

it("rates a re-queued card again after it left the visible stack", async () => {
  const { log, rate } = start(4);
  await rate("Hard");
  await rate("Easy");
  await rate("Easy");
  await rate("Easy");
  await rate("Easy");
  expect(log).toEqual(["a:down", "b:right", "c:right", "d:right", "a:right"]);
  expect(screen.getByTestId("done")).toBeInTheDocument();
});

it("rates a card re-queued inside the visible stack when it returns to the top", async () => {
  const { log, rate } = start(3);
  await rate("Hard");
  await rate("Easy");
  await rate("Easy");
  await rate("Easy");
  expect(log).toEqual(["a:down", "b:right", "c:right", "a:right"]);
  expect(screen.getByTestId("done")).toBeInTheDocument();
});

it("commits twice when the only card is rated Hard twice", async () => {
  const { log, rate } = start(1);
  await rate("Hard");
  await rate("Hard");
  expect(log).toEqual(["a:down", "a:down"]);
  await rate("Easy");
  expect(screen.getByTestId("done")).toBeInTheDocument();
});

it("accepts Easy as soon as the only card remounts after two Hard ratings", () => {
  reducedMotion = true;
  const log: string[] = [];
  renderWithIntl(
    <Harness
      count={1}
      offset={5}
      displayMode="ALWAYS_VISIBLE"
      log={log}
      onLayout={() => {
        if (log.length === 2) screen.getByRole("button", { name: "Rate as Easy" }).click();
      }}
    />,
  );
  clickRating("Hard");
  clickRating("Hard");
  expect(log).toEqual(["a:down", "a:down", "a:right"]);
  expect(screen.getByTestId("done")).toBeInTheDocument();
});

it("shows a re-queued single card front-only again in FLIP_TO_REVEAL", async () => {
  reducedMotion = true;
  const { rate } = start(1, 5, "FLIP_TO_REVEAL");
  fireEvent.click(screen.getByTestId("swipe-card"));
  expect(screen.getByText("back-a")).toBeInTheDocument();
  await rate("Hard");
  expect(screen.getByText("front-a")).toBeInTheDocument();
  expect(screen.queryByText("back-a")).not.toBeInTheDocument();
});

it("commits every rating exactly once until all cards are Easy (property)", () => {
  reducedMotion = true;
  fc.assert(
    fc.property(
      fc.integer({ min: 1, max: 5 }),
      fc.integer({ min: 1, max: 5 }),
      fc.array(fc.constantFrom<Rating>("Again", "Hard", "Easy"), { maxLength: 10 }),
      (count, offset, ratings) => {
        let model = makeCards(count);
        const { log, unmount } = start(count, offset);
        try {
          let step = 0;
          while (hasCards(model)) {
            const name = ratings[step] ?? "Easy";
            const direction = directions[name];
            const id = model[0].id;
            clickRating(name);
            expect(log).toHaveLength(step + 1);
            expect(log[step]).toBe(`${id}:${direction}`);
            model = requeue(model, id, RATING_META[direction].tone, offset);
            step++;
          }
          expect(screen.getByTestId("done")).toBeInTheDocument();
        } finally {
          unmount();
        }
      },
    ),
    { numRuns: 25 },
  );
});
