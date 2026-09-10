/** Presentation helpers shared by the tables and panels. */

const relative = new Intl.RelativeTimeFormat(undefined, { numeric: 'auto' })

/** "just now", "3 minutes ago", "yesterday", else a short date. */
export function timeAgo(iso: string, now = Date.now()): string {
  const t = new Date(iso).getTime()
  if (Number.isNaN(t)) return ''
  const seconds = Math.round((t - now) / 1000)
  const abs = Math.abs(seconds)
  if (abs < 45) return 'just now'
  if (abs < 3600) return relative.format(Math.round(seconds / 60), 'minute')
  if (abs < 86_400) return relative.format(Math.round(seconds / 3600), 'hour')
  if (abs < 14 * 86_400) return relative.format(Math.round(seconds / 86_400), 'day')
  return new Date(iso).toLocaleDateString(undefined, {
    year: 'numeric',
    month: 'short',
    day: 'numeric',
  })
}

/** Full timestamp for tooltips. */
export function fullTime(iso: string): string {
  const d = new Date(iso)
  return Number.isNaN(d.getTime()) ? '' : d.toLocaleString()
}

/** Splits a key into its path and its last segment: jellyfin/DB_PASSWORD → ["jellyfin/", "DB_PASSWORD"]. */
export function splitKey(key: string): [string, string] {
  const i = key.lastIndexOf('/')
  return i < 0 ? ['', key] : [key.slice(0, i + 1), key.slice(i + 1)]
}

/** One pattern per line or comma, trimmed, blanks dropped, duplicates removed. */
export function parsePatterns(text: string): string[] {
  const seen = new Set<string>()
  for (const raw of text.split(/[\n,]/)) {
    const p = raw.trim()
    if (p) seen.add(p)
  }
  return [...seen]
}
