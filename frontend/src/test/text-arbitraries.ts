import fc from "fast-check";
import { fieldIssue } from "@/schemas/field-issue";

// Keep Go's unicode.IsSpace list independent of trimLikeGo so the property cannot test itself.
export const GO_SPACES = Array.from(
  "\t\n\v\f\r \u0085\u00A0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006" +
    "\u2007\u2008\u2009\u200A\u2028\u2029\u202F\u205F\u3000",
);

// CR and LF together form a single grapheme.
const INNER_SPACES = GO_SPACES.filter((c) => c !== "\r" && c !== "\n");
const pad = fc.string({ unit: fc.constantFrom(...GO_SPACES), maxLength: 3 });

// Cf and default-ignorable, default-ignorable only, Cc only, Cf only.
export const INVISIBLE_CHARS = [
  "\u200B",
  "\uFEFF",
  "\u00AD",
  "\u034F",
  "\u0001",
  "\u0600",
  "\uFFF9",
] as const;
const UNSTORABLE_CHARS = ["\0", "\uD800", "\uDC00"] as const;

const ZWJ_FAMILY = "\u{1F468}\u200D\u{1F469}\u200D\u{1F467}\u200D\u{1F466}";

// Each entry must stay one UAX #29 grapheme next to other entries or Go spaces.
// No combination may form a reserved display name.
const GRAPHEMES = [
  "a",
  "Z",
  "7",
  "-",
  "\u00E9",
  "e\u0301",
  ZWJ_FAMILY,
  "\u{1F1EF}\u{1F1F5}",
] as const;

type PaddedText = { raw: string; trimmed: string; graphemes: number };

export function paddedText(max: number): fc.Arbitrary<PaddedText> {
  const count = fc.oneof(
    fc.integer({ min: 0, max: 2 }),
    fc.integer({ min: Math.max(0, max - 2), max: max + 2 }),
    fc.integer({ min: 0, max: max + 2 }),
  );
  const solid = fc.constantFrom(...GRAPHEMES);
  const inner = fc.oneof(solid, fc.constantFrom(...INNER_SPACES));
  const core = count.chain((n) =>
    n < 2
      ? fc.array(solid, { minLength: n, maxLength: n })
      : fc
          .tuple(solid, fc.array(inner, { minLength: n - 2, maxLength: n - 2 }), solid)
          .map(([first, middle, last]) => [first, ...middle, last]),
  );
  return fc.tuple(pad, core, pad).map(([lead, parts, trail]) => {
    const trimmed = parts.join("");
    return { raw: lead + trimmed + trail, trimmed, graphemes: parts.length };
  });
}

// Random generation can miss boundaries. Each ZWJ family spans multiple code units but one grapheme.
export function boundedTextExamples(max: number): [PaddedText][] {
  return [0, max, max + 1].map((graphemes) => {
    const trimmed = ZWJ_FAMILY.repeat(graphemes);
    return [{ raw: ` ${trimmed} `, trimmed, graphemes }];
  });
}

type SafeParse =
  { success: true; data: unknown } | { success: false; error: { issues: { message: string }[] } };

export function assertTextRejectionLaw(
  parse: (raw: string) => SafeParse,
  { required, unstorable }: { required?: string; unstorable: string },
): void {
  const rejectsWith = (raw: string, message: string) => {
    const result = parse(raw);
    return !result.success && result.error.issues.some((issue) => issue.message === message);
  };

  if (required !== undefined) {
    const invisible = fc.string({
      unit: fc.constantFrom(...INVISIBLE_CHARS),
      minLength: 1,
      maxLength: 3,
    });
    fc.assert(
      fc.property(pad, invisible, pad, (lead, text, trail) =>
        rejectsWith(lead + text + trail, required),
      ),
    );
  }

  const graphemes = fc.array(fc.constantFrom(...GRAPHEMES), { minLength: 1, maxLength: 3 });
  fc.assert(
    fc.property(
      pad,
      graphemes,
      fc.constantFrom(...UNSTORABLE_CHARS),
      fc.nat(),
      pad,
      (lead, parts, char, position, trail) => {
        const index = position % (parts.length + 1);
        const text = [...parts.slice(0, index), char, ...parts.slice(index)].join("");
        return rejectsWith(lead + text + trail, unstorable);
      },
    ),
  );
}

export function assertBoundedTextLaw(
  parse: (raw: string) => SafeParse,
  pick: (data: never) => unknown,
  { max, required }: { max: number; required?: boolean },
): void {
  fc.assert(
    fc.property(paddedText(max), ({ raw, trimmed, graphemes }) => {
      const r = parse(raw);
      const messages = r.success ? [] : r.error.issues.map((i) => i.message);
      if (graphemes === 0 && required) return messages.includes(fieldIssue("required"));
      if (graphemes > max) return messages.includes(fieldIssue("tooLong", { max }));
      return r.success && pick(r.data as never) === trimmed;
    }),
    { examples: boundedTextExamples(max) },
  );
}
