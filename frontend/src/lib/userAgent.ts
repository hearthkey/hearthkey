/**
 * Reads a stored `User-Agent` string into a browser name and an operating
 * system, for the sessions table (M5.2): a short "Browser on OS" line with
 * the raw string kept in a tooltip for whoever wants it. This only extracts
 * the two names; the sentence they go into is a catalogue message (`account.tsx`),
 * since "Firefox" and "Linux" are names, not English prose, but the word for
 * "unknown" is. This is deliberately small: it recognises what a homelab
 * actually sees and returns null rather than guessing at anything else.
 */

interface Pattern {
  name: string;
  test: RegExp;
}

// Order matters: an engine that also carries another browser's token (Edge
// and Opera both carry "Chrome"; a mobile Safari carries "Version/… Safari/…"
// only once "CriOS"/"FxiOS" are ruled out) is checked first.
const browsers: Pattern[] = [
  { name: 'Edge', test: /Edg(?:A|iOS)?\// },
  { name: 'Opera', test: /OPR\/|Opera/ },
  { name: 'Chrome', test: /CriOS\/|Chrome\// },
  { name: 'Firefox', test: /FxiOS\/|Firefox\// },
  { name: 'Safari', test: /Version\/.*Safari\/|Safari\// },
];

const systems: Pattern[] = [
  { name: 'iPhone', test: /iPhone/ },
  { name: 'iPad', test: /iPad/ },
  { name: 'Android', test: /Android/ },
  { name: 'macOS', test: /Mac OS X|Macintosh/ },
  { name: 'Windows', test: /Windows/ },
  { name: 'Linux', test: /Linux/ },
  { name: 'ChromeOS', test: /CrOS/ },
];

export interface ParsedUserAgent {
  browser: string | null;
  os: string | null;
}

export function parseUserAgent(userAgent: string): ParsedUserAgent {
  const ua = userAgent.trim();
  return {
    browser: browsers.find((b) => b.test.test(ua))?.name ?? null,
    os: systems.find((s) => s.test.test(ua))?.name ?? null,
  };
}
