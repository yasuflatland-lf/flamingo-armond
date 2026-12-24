type FitParams = {
  availableWidth: number;
  intrinsicWidth: number;
  maxPx: number;
  minPx: number;
};

// For a given string, text width scales roughly linearly with font size.
export function computeFitFontSize({
  availableWidth,
  intrinsicWidth,
  maxPx,
  minPx,
}: FitParams): number {
  if (availableWidth <= 0 || intrinsicWidth <= 0) return maxPx;
  if (intrinsicWidth <= availableWidth) return maxPx;
  const scaled = Math.floor((maxPx * availableWidth) / intrinsicWidth);
  return Math.max(minPx, scaled);
}

// Binary search assumes that if a size fits, every smaller size also fits.
export function solveFitBySearch(
  fits: (px: number) => boolean,
  minPx: number,
  maxPx: number,
): number {
  let lo = minPx;
  let hi = Math.floor(maxPx);
  let best = minPx;
  while (lo <= hi) {
    const mid = Math.floor((lo + hi) / 2);
    if (fits(mid)) {
      best = mid;
      lo = mid + 1;
    } else {
      hi = mid - 1;
    }
  }
  return best;
}
