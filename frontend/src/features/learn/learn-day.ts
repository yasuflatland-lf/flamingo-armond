// Day-scoped client state must expire at the server's `StartOfLearnDay` boundary.
export function learnDayKey(now: Date = new Date()): string {
  return now.toISOString().slice(0, 10);
}
