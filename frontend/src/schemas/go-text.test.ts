import fc from "fast-check";
import { describe, expect, it } from "vitest";
import { GO_SPACES } from "@/test/text-arbitraries";
import {
  hasVisibleText,
  isStorableText,
  reservedNameKey,
  toLowerLikeGo,
  trimLikeGo,
} from "./go-text";
import { reservedDisplayNames } from "./profile";

const GO_SPACE_CODE_POINTS = [
  0x0009, 0x000a, 0x000b, 0x000c, 0x000d, 0x0020, 0x0085, 0x00a0, 0x1680, 0x2000, 0x2001, 0x2002,
  0x2003, 0x2004, 0x2005, 0x2006, 0x2007, 0x2008, 0x2009, 0x200a, 0x2028, 0x2029, 0x202f, 0x205f,
  0x3000,
];

describe("trimLikeGo", () => {
  it("keeps U+FEFF, which Go TrimSpace does not strip", () => {
    expect(trimLikeGo("\uFEFF")).toBe("\uFEFF");
    expect(trimLikeGo("\uFEFFa\uFEFF")).toBe("\uFEFFa\uFEFF");
  });

  it("strips U+0085, which String.prototype.trim keeps", () => {
    expect(trimLikeGo("\u0085")).toBe("");
    expect(trimLikeGo(" \u0085a\u3000 ")).toBe("a");
  });

  it("keeps interior whitespace", () => {
    expect(trimLikeGo(" a b ")).toBe("a b");
  });

  // A backtracking trim regex would time out on this input.
  it("trims a long interior whitespace run in linear time", () => {
    const s = `a${" ".repeat(300_000)}b`;
    expect(trimLikeGo(` ${s} `)).toBe(s);
  });

  it("strips nothing else in the BMP", () => {
    const stripped: number[] = [];
    for (let codePoint = 0; codePoint <= 0xffff; codePoint++) {
      if (codePoint >= 0xd800 && codePoint <= 0xdfff) continue;
      const c = String.fromCodePoint(codePoint);
      if (trimLikeGo(`${c}a${c}`) === "a") stripped.push(codePoint);
    }
    expect(stripped).toEqual(GO_SPACE_CODE_POINTS);
  });
});

describe("toLowerLikeGo", () => {
  it("maps U+0130 to plain i like Go strings.ToLower", () => {
    expect(toLowerLikeGo("ADM\u0130N")).toBe("admin");
    expect(toLowerLikeGo("\u0130")).toBe("i");
  });

  it("does not apply final-sigma context", () => {
    expect(toLowerLikeGo("\u039f\u0394\u039f\u03a3")).toBe("\u03bf\u03b4\u03bf\u03c3");
  });

  it("lowercases supplementary-plane letters per code point", () => {
    expect(toLowerLikeGo("\u{10400}")).toBe("\u{10428}");
  });

  it("lowercases ASCII", () => {
    expect(toLowerLikeGo("Admin")).toBe("admin");
  });
});

describe("hasVisibleText", () => {
  it("rejects Go spaces, controls, formatting and default ignorable characters", () => {
    for (const c of [...GO_SPACES, "\u200B", "\uFEFF", "\u00AD", "\u0001", "\u034F"]) {
      expect(hasVisibleText(c)).toBe(false);
    }
  });

  it("accepts a family emoji with joiners", () => {
    expect(hasVisibleText("\u{1F468}\u200D\u{1F469}\u200D\u{1F467}\u200D\u{1F466}")).toBe(true);
  });
});

describe("isStorableText", () => {
  it("rejects NUL and lone surrogates but accepts paired surrogates", () => {
    for (const c of ["\0", "\uD800", "\uDC00"]) {
      expect(isStorableText(c)).toBe(false);
    }
    expect(isStorableText("\uD83D\uDE00")).toBe(true);
  });
});

describe("reservedNameKey", () => {
  it("recovers reserved words from fullwidth and invisible variants", () => {
    fc.assert(
      fc.property(
        fc.constantFrom(...reservedDisplayNames),
        fc.constantFrom("\u200B", "\uFEFF", "\u00AD", "\u034F", "\u0001"),
        (word, invisible) => {
          const fullwidth = Array.from(word, (c) =>
            String.fromCharCode(c.charCodeAt(0) + 0xfee0),
          ).join("");
          expect(reservedNameKey(fullwidth)).toBe(word);
          expect(reservedNameKey(Array.from(word).join(invisible))).toBe(word);
        },
      ),
    );
  });

  it("trims exposed whitespace and preserves interior whitespace", () => {
    expect(reservedNameKey("\u200B Admin \u200B")).toBe("admin");
    expect(reservedNameKey("ad\tmin")).toBe("ad\tmin");
  });
});
