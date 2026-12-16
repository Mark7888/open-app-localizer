/** "2 minutes ago" for a time in Unix milliseconds, relative to now. Under a minute is "just now" (returned as ""). */
export function relativeTime(ms: number, now: number, language: string): string {
  const seconds = Math.round((ms - now) / 1000);
  if (Math.abs(seconds) < 60) return "";
  const rtf = new Intl.RelativeTimeFormat(language, { numeric: "auto" });
  const minutes = Math.round(seconds / 60);
  if (Math.abs(minutes) < 60) return rtf.format(minutes, "minute");
  const hours = Math.round(minutes / 60);
  if (Math.abs(hours) < 24) return rtf.format(hours, "hour");
  return rtf.format(Math.round(hours / 24), "day");
}
