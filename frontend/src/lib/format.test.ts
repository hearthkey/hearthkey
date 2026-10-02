import { afterAll, beforeAll, describe, expect, it } from 'vitest';
import { overwriteGetLocale } from '@/paraglide/runtime';
import type { Locale } from '@/paraglide/runtime';
import { durationLeft, durationOf, fullTime, shortDate, splitKey, timeAgo } from './format';

describe('timeAgo', () => {
  const now = Date.parse('2026-09-10T12:00:00Z');
  it('describes recent times relative to now', () => {
    expect(timeAgo('2026-09-10T11:59:50Z', now)).toBe('just now');
    expect(timeAgo('2026-09-10T11:30:00Z', now)).toBe('30 minutes ago');
    expect(timeAgo('2026-09-10T09:00:00Z', now)).toBe('3 hours ago');
    expect(timeAgo('2026-09-09T12:00:00Z', now)).toBe('yesterday');
  });
  it('falls back to a date for older times and blank for garbage', () => {
    expect(timeAgo('2026-01-15T12:00:00Z', now)).toMatch(/2026/);
    expect(timeAgo('nope', now)).toBe('');
  });
});

describe('the chosen locale, not the runner default', () => {
  // The cases above read the locale src/test/setup.ts pins to English. These
  // move it to prove the formatters follow getLocale() rather than whatever
  // the machine running the suite happens to prefer. German is not a shipped
  // locale, hence the cast; Intl takes any well-formed tag.
  beforeAll(() => overwriteGetLocale(() => 'de' as Locale));
  afterAll(() => overwriteGetLocale(() => 'en'));

  const now = Date.parse('2026-09-10T12:00:00Z');

  it('formats relative times in it', () => {
    expect(timeAgo('2026-09-10T11:30:00Z', now)).toBe('vor 30 Minuten');
    expect(timeAgo('2026-09-09T12:00:00Z', now)).toBe('gestern');
  });

  // The day can land either side of midnight depending on the runner's zone,
  // so these pin the shape German gives them, not the digits.
  it('formats dates and timestamps in it', () => {
    expect(timeAgo('2026-01-15T12:00:00Z', now)).toMatch(/^\d{1,2}\. Jan\. 2026$/);
    expect(fullTime('2026-01-15T12:00:00Z')).toMatch(/^\d{1,2}\.\d{1,2}\.2026, /);
  });

  it('still says "just now" from the catalogue', () => {
    expect(timeAgo('2026-09-10T11:59:50Z', now)).toBe('just now');
  });
});

describe('splitKey', () => {
  it('separates the path from the last segment', () => {
    expect(splitKey('jellyfin/DB_PASSWORD')).toEqual(['jellyfin/', 'DB_PASSWORD']);
    expect(splitKey('a/b/c')).toEqual(['a/b/', 'c']);
    expect(splitKey('TZ')).toEqual(['', 'TZ']);
  });
});

describe('durationLeft', () => {
  const now = Date.parse('2026-09-10T12:00:00Z');
  it('says how long is left, in one or two units', () => {
    expect(durationLeft('2026-09-10T15:12:00Z', now)).toBe('3 hr 12 min');
    expect(durationLeft('2026-09-10T15:00:00Z', now)).toBe('3 hr');
    expect(durationLeft('2026-09-10T12:45:00Z', now)).toBe('45 min');
    expect(durationLeft('2026-09-16T18:00:00Z', now)).toBe('6 days 6 hr');
  });
  it('never counts backwards, and says nothing about garbage', () => {
    expect(durationLeft('2026-09-09T12:00:00Z', now)).toBe('0 min');
    expect(durationLeft('nope', now)).toBe('');
  });
});

describe('shortDate', () => {
  it('is a day without a year or a time', () => {
    expect(shortDate('2026-09-14T12:00:00Z')).toMatch(/^(Sep 14|14 Sep)$/);
    expect(shortDate('nope')).toBe('');
  });
});

describe('durationOf', () => {
  it('says a limit in the largest unit that is exact', () => {
    expect(durationOf(2_592_000)).toBe('30 days');
    expect(durationOf(43_200)).toBe('12 hours');
    expect(durationOf(300)).toBe('5 minutes');
    expect(durationOf(90)).toBe('90 seconds');
  });
});
