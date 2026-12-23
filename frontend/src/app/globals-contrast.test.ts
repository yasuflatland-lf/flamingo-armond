import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";

const css = readFileSync(new URL("./globals.css", import.meta.url), "utf8");
const root = css.replace(/\/\*[\s\S]*?\*\//g, "").match(/:root\s*\{([^}]*)\}/)?.[1];

function clamp(channel: number): number {
  return Math.max(0, Math.min(1, channel));
}

function relativeLuminance(token: string): number {
  const value = root?.match(new RegExp(`(?:^|;)\\s*--${token}\\s*:\\s*oklch\\(([^)]*)\\)`))?.[1];
  if (!value || value.includes("/")) {
    throw new Error(`Expected an opaque oklch color for --${token} in :root`);
  }

  const [lightness = "", chroma, hue] = value.trim().split(/\s+/);
  const L = lightness.endsWith("%") ? Number(lightness.slice(0, -1)) / 100 : Number(lightness);
  const radians = (Number(hue) * Math.PI) / 180;
  const a = Number(chroma) * Math.cos(radians);
  const b = Number(chroma) * Math.sin(radians);

  // CSS Color 4: OKLab to linear sRGB via LMS.
  const l = (L + 0.3963377774 * a + 0.2158037573 * b) ** 3;
  const m = (L - 0.1055613458 * a - 0.0638541728 * b) ** 3;
  const s = (L - 0.0894841775 * a - 1.291485548 * b) ** 3;
  const red = clamp(4.0767416621 * l - 3.3077115913 * m + 0.2309699292 * s);
  const green = clamp(-1.2684380046 * l + 2.6097574011 * m - 0.3413193965 * s);
  const blue = clamp(-0.0041960863 * l - 0.7034186147 * m + 1.707614701 * s);
  return 0.2126 * red + 0.7152 * green + 0.0722 * blue;
}

it("globals.css defines no dark theme and no unused sidebar-primary token", () => {
  expect(css).not.toContain(".dark");
  expect(css).not.toContain("@custom-variant dark");
  expect(css).not.toContain("sidebar-primary");
});

describe("token contrast in globals.css", () => {
  it.each([
    ["destructive-foreground", "destructive"],
    ["destructive", "card"],
    ["brand-link", "card"],
    ["warning-foreground", "card"],
    ["warning-foreground", "warning"],
    ["cefr-a-foreground", "cefr-a"],
    ["cefr-a-foreground", "card"],
    ["cefr-b-foreground", "cefr-b"],
    ["cefr-b-foreground", "card"],
    ["cefr-c-foreground", "cefr-c"],
    ["cefr-c-foreground", "card"],
  ])("--%s on --%s is WCAG AA (>= 4.5:1)", (foreground, background) => {
    const fg = relativeLuminance(foreground);
    const bg = relativeLuminance(background);
    const ratio = (Math.max(fg, bg) + 0.05) / (Math.min(fg, bg) + 0.05);
    expect(ratio).toBeGreaterThanOrEqual(4.5);
  });
});
