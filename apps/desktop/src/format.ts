export function formatBytes(n: number): string {
  if (!Number.isFinite(n) || n < 1024) return `${Math.max(0, Math.round(n || 0))} B`;
  const units = ["KiB", "MiB", "GiB", "TiB", "PiB"];
  let v = n / 1024;
  let i = 0;
  while (v >= 1024 && i < units.length - 1) {
    v /= 1024;
    i++;
  }
  return `${v.toFixed(v >= 100 ? 0 : 1)} ${units[i]}`;
}

/** Derives a valid profile name (CLI rule: [A-Za-z0-9][A-Za-z0-9._-]{0,63}) from a URL. */
export function suggestName(url: string, taken: string[] = []): string {
  let base = "subscription";
  try {
    const host = new URL(url.trim()).hostname;
    const cleaned = host.replace(/^www\./, "").replace(/[^A-Za-z0-9._-]+/g, "-").replace(/^[^A-Za-z0-9]+/, "");
    if (cleaned) base = cleaned.slice(0, 60);
  } catch {
    /* keep the default */
  }
  if (!taken.includes(base)) return base;
  for (let i = 2; ; i++) {
    const candidate = `${base}-${i}`;
    if (!taken.includes(candidate)) return candidate;
  }
}

export const PROFILE_NAME_RE = /^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$/;

export function isHttpUrl(s: string): boolean {
  try {
    const u = new URL(s.trim());
    return u.protocol === "http:" || u.protocol === "https:";
  } catch {
    return false;
  }
}

export function stripAnsi(s: string): string {
  // eslint-disable-next-line no-control-regex
  return s.replace(/\x1b\[[0-9;]*m/g, "");
}

export type LogLevel = "error" | "warn" | "info" | "debug";

export function logLevel(line: string): LogLevel {
  if (/\b(FATAL|PANIC|ERROR)\b/.test(line)) return "error";
  if (/\bWARN(ING)?\b/.test(line)) return "warn";
  if (/\b(DEBUG|TRACE)\b/.test(line)) return "debug";
  return "info";
}
