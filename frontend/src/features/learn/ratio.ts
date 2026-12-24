// Scaling before dividing avoids rounding error.

export const MIN = 5;
// The FSRS discovery-first floor reserves at least 20% for reviews while they remain.
export const MAX = 80;
export const STEP = 5;

export type Ratio = { numerator: number; denominator: number };

// With 0 <= n <= d <= 100, the operands are safe integers and non-integral quotients are
// at least 0.005 from an integer, so floating-point rounding cannot affect the floor.
export function shareTenths({ numerator, denominator }: Ratio): number {
  return Math.floor((2000 * numerator + denominator) / (2 * denominator));
}

export function gridPercent({ numerator, denominator }: Ratio): number {
  const gridIndex = Math.floor((40 * numerator + denominator) / (2 * denominator));
  return Math.min(MAX, Math.max(MIN, STEP * gridIndex));
}

export function equalsPercent({ numerator, denominator }: Ratio, percent: number): boolean {
  return 100 * numerator === percent * denominator;
}

// The quotient is the nearest double to the decimal, so it prints back as the same one-decimal string.
export function tenthsToPercent(tenths: number): number {
  return tenths / 10;
}
