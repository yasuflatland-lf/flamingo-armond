import fc from "fast-check";
import { describe, expect, it } from "vitest";
import {
  ONBOARDING_COOKIE_TTL_SECONDS,
  signOnboardingCookie,
  verifyOnboardingCookie,
} from "./onboarding-cookie";

const SECRET = "test-secret-that-is-at-least-32-characters";
const SUB = "11111111-1111-4111-8111-111111111111";
const NOW = 1_700_000_000_000;
const TTL = ONBOARDING_COOKIE_TTL_SECONDS;

// Web Crypto rejects a zero-length HMAC key.
const nonEmpty = fc.string({ minLength: 1 });
// A length-only MAC would pass if the generated values always differed in length.
const distinctPair = fc.tuple(nonEmpty, nonEmpty).filter(([a, b]) => a !== b);

const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_";
const tampering = fc.record({
  kind: fc.constantFrom("expiry", "truncate", "append", "substitute", "hexExpiry"),
  k: fc.integer({ min: 1, max: TTL - 1 }),
  n: fc.nat(),
  suffix: fc.constantFrom("A", "0", ".", ".x"),
  at: fc.nat(),
  character: fc.constantFrom(...Array.from(alphabet)),
});

type Tampering = typeof tampering extends fc.Arbitrary<infer T> ? T : never;

function tamper(value: string, edit: Tampering): string {
  const [version, expiry, mac] = value.split(".");
  if (!mac) throw new Error("Missing MAC in signed cookie");
  const exp = Number(expiry);
  switch (edit.kind) {
    case "expiry":
      return `${version}.${exp - edit.k}.${mac}`;
    case "truncate":
      return `${version}.${expiry}.${mac.slice(0, edit.n % mac.length)}`;
    case "append":
      return value + edit.suffix;
    case "substitute": {
      const i = edit.at % value.length;
      const replacement =
        value[i] === edit.character
          ? alphabet.charAt((alphabet.indexOf(edit.character) + 1) % alphabet.length)
          : edit.character;
      return value.slice(0, i) + replacement + value.slice(i + 1);
    }
    case "hexExpiry":
      return `${version}.0x${exp.toString(16)}.${mac}`;
  }
}

describe("onboarding cookie", () => {
  it("verifies its own value exactly while now sits in [exp - TTL, exp) (property)", async () => {
    await fc.assert(
      fc.asyncProperty(
        nonEmpty,
        nonEmpty,
        fc.integer({ min: 1e12, max: 2e12 }),
        // Uniform sampling over ±TTL hits the expiry second only ~1/7200 of the time,
        // so 100 runs would likely miss the expiry boundary.
        fc.oneof(
          fc.integer({ min: -(TTL + 10) * 1000, max: (TTL + 10) * 1000 }),
          fc.integer({ min: -1500, max: 1500 }),
          fc.integer({ min: TTL * 1000 - 1500, max: TTL * 1000 + 1500 }),
        ),
        async (secret, sub, t, dt) => {
          const value = await signOnboardingCookie(secret, sub, t);
          const exp = Math.floor(t / 1000) + TTL;
          const now = Math.floor((t + dt) / 1000);
          const fresh = exp > now && exp <= now + TTL;
          expect(await verifyOnboardingCookie(value, secret, sub, t + dt)).toBe(fresh);
        },
      ),
    );
  });

  it("rejects its value for any other sub, any other secret, or any tampered copy (property)", async () => {
    await fc.assert(
      fc.asyncProperty(
        distinctPair,
        distinctPair,
        tampering,
        async ([secret, otherSecret], [sub, otherSub], edit) => {
          const value = await signOnboardingCookie(secret, sub, NOW);
          const tampered = tamper(value, edit);
          expect(await verifyOnboardingCookie(value, secret, otherSub, NOW)).toBe(false);
          expect(await verifyOnboardingCookie(value, otherSecret, sub, NOW)).toBe(false);
          expect(await verifyOnboardingCookie(tampered, secret, sub, NOW)).toBe(false);
        },
      ),
    );
  });

  it("emits a versioned three-part value whose MAC is not the sub", async () => {
    const value = await signOnboardingCookie(SECRET, SUB, NOW);
    const parts = value.split(".");
    expect(parts).toHaveLength(3);
    expect(parts[0]).toBe("v1");
    expect(value).not.toContain(SUB);
  });

  it.each([
    ["undefined", undefined],
    ["empty", ""],
    ["one part", "v1"],
    ["two parts", "v1.1700003600"],
    ["four parts", "v1.1700003600.mac.extra"],
    ["wrong version", "v2.1700003600.mac"],
    ["non-numeric expiry", "v1.not-a-number.mac"],
  ])("rejects a malformed value (%s)", async (_label, value) => {
    await expect(verifyOnboardingCookie(value, SECRET, SUB, NOW)).resolves.toBe(false);
  });

  it("rejects verification with an empty sub", async () => {
    const value = await signOnboardingCookie(SECRET, SUB, NOW);
    await expect(verifyOnboardingCookie(value, SECRET, "", NOW)).resolves.toBe(false);
  });
});
