// @vitest-environment node
import fc from "fast-check";
import { describe, expect, it } from "vitest";
import { encodeUtf8Base64 } from "./encode-utf8-base64";

function legacyEncode(text: string): string {
  return btoa(unescape(encodeURIComponent(text)));
}

function decodeBase64Utf8(encoded: string): string {
  return new TextDecoder().decode(Uint8Array.from(atob(encoded), (c) => c.charCodeAt(0)));
}

describe("encodeUtf8Base64", () => {
  it("matches the legacy btoa(unescape(encodeURIComponent)) output for well-formed text around the chunk boundary (property)", () => {
    const padding = fc.constantFrom(0, 0x7ffd, 0x7ffe, 0x7fff, 0x8000, 0xfffe, 0xffff, 200_000);
    const suffix = fc.string({
      unit: fc.constantFrom("a", "\t", "\u00e9", "\u3042", "\u{1f600}", "\ufeff"),
      maxLength: 4,
    });
    fc.assert(
      fc.property(padding, suffix, (pad, tail) => {
        const s = "a".repeat(pad) + tail;
        expect(encodeUtf8Base64(s)).toBe(legacyEncode(s));
      }),
    );
  });

  it("replaces a lone surrogate with U+FFFD instead of throwing", () => {
    expect(encodeUtf8Base64("\ude00")).toBe("77+9");
    expect(encodeUtf8Base64("a\ud83d")).toBe("Ye+/vQ==");
    expect(encodeUtf8Base64("a\tb\ude00")).toBe("YQli77+9");
  });

  it("decodes to the TextEncoder/TextDecoder normalisation of any DOM string (property)", () => {
    const domString = fc.string({
      unit: fc.constantFrom("a", "\t", "\n", "\u3042", "\u{1f600}", "\ud83d", "\ude00", "\u00e9"),
      maxLength: 12,
    });
    fc.assert(
      fc.property(domString, (s) => {
        const expected = new TextDecoder().decode(new TextEncoder().encode(s));
        expect(decodeBase64Utf8(encodeUtf8Base64(s))).toBe(expected);
      }),
    );
  });
});
