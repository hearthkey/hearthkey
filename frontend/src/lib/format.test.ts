import { describe, expect, it } from 'vitest'
import { parsePatterns, splitKey, timeAgo } from './format'

describe('timeAgo', () => {
  const now = Date.parse('2026-09-10T12:00:00Z')
  it('describes recent times relative to now', () => {
    expect(timeAgo('2026-09-10T11:59:50Z', now)).toBe('just now')
    expect(timeAgo('2026-09-10T11:30:00Z', now)).toBe('30 minutes ago')
    expect(timeAgo('2026-09-10T09:00:00Z', now)).toBe('3 hours ago')
    expect(timeAgo('2026-09-09T12:00:00Z', now)).toBe('yesterday')
  })
  it('falls back to a date for older times and blank for garbage', () => {
    expect(timeAgo('2026-01-15T12:00:00Z', now)).toMatch(/2026/)
    expect(timeAgo('nope', now)).toBe('')
  })
})

describe('splitKey', () => {
  it('separates the path from the last segment', () => {
    expect(splitKey('jellyfin/DB_PASSWORD')).toEqual(['jellyfin/', 'DB_PASSWORD'])
    expect(splitKey('a/b/c')).toEqual(['a/b/', 'c'])
    expect(splitKey('TZ')).toEqual(['', 'TZ'])
  })
})

describe('parsePatterns', () => {
  it('accepts lines and commas, trims, and dedupes', () => {
    expect(parsePatterns('jellyfin/*\n shared/TZ ,, jellyfin/*\n\n')).toEqual([
      'jellyfin/*',
      'shared/TZ',
    ])
    expect(parsePatterns('')).toEqual([])
  })
})
