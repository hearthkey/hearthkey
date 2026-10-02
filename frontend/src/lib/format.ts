/** Presentation helpers shared by the tables and panels. */
import { m } from '@/paraglide/messages';
import { getLocale } from './i18n';

/**
 * Dates take the locale the messages take, not the browser's, so a date and
 * the sentence around it always agree. Intl caches its own formatters, so
 * building one per call is cheap and correct after a locale change.
 */
const relative = () => new Intl.RelativeTimeFormat(getLocale(), { numeric: 'auto' });

/** "just now", "3 minutes ago", "yesterday", else a short date. */
export function timeAgo(iso: string, now = Date.now()): string {
  const t = new Date(iso).getTime();
  if (Number.isNaN(t)) return '';
  const seconds = Math.round((t - now) / 1000);
  const abs = Math.abs(seconds);
  if (abs < 45) return m.time_just_now();
  if (abs < 3600) return relative().format(Math.round(seconds / 60), 'minute');
  if (abs < 86_400) return relative().format(Math.round(seconds / 3600), 'hour');
  if (abs < 14 * 86_400) return relative().format(Math.round(seconds / 86_400), 'day');
  return new Date(iso).toLocaleDateString(getLocale(), {
    year: 'numeric',
    month: 'short',
    day: 'numeric',
  });
}

/** Full timestamp for tooltips. */
export function fullTime(iso: string): string {
  const d = new Date(iso);
  return Number.isNaN(d.getTime()) ? '' : d.toLocaleString(getLocale());
}

/** Same calendar day as `now`, in the viewer's own timezone. */
export function isToday(iso: string, now = Date.now()): boolean {
  const d = new Date(iso);
  const n = new Date(now);
  return (
    d.getFullYear() === n.getFullYear() &&
    d.getMonth() === n.getMonth() &&
    d.getDate() === n.getDate()
  );
}

/** "7 Sep": for a date shown beside other short facts, never a sentence on its own. */
export function shortDate(iso: string): string {
  const d = new Date(iso);
  return Number.isNaN(d.getTime())
    ? ''
    : d.toLocaleDateString(getLocale(), { month: 'short', day: 'numeric' });
}

/** Splits a key into its path and its last segment: jellyfin/DB_PASSWORD → ["jellyfin/", "DB_PASSWORD"]. */
export function splitKey(key: string): [string, string] {
  const i = key.lastIndexOf('/');
  return i < 0 ? ['', key] : [key.slice(0, i + 1), key.slice(i + 1)];
}

const unitAmount = (value: number, unit: 'day' | 'hour' | 'minute') =>
  new Intl.NumberFormat(getLocale(), { style: 'unit', unit, unitDisplay: 'short' }).format(value);

/**
 * How long is left, as one or two units: "3 hr 12 min", "6 days". Used by the
 * badge on a temporary grant, so it says a length of time rather than a date.
 * Anything already past is zero minutes, never a negative number.
 */
export function durationLeft(iso: string, now = Date.now()): string {
  const end = new Date(iso).getTime();
  if (Number.isNaN(end)) return '';
  const minutes = Math.max(0, Math.round((end - now) / 60_000));
  const days = Math.floor(minutes / 1440);
  if (days >= 1) {
    const hours = Math.floor((minutes - days * 1440) / 60);
    return hours
      ? `${unitAmount(days, 'day')} ${unitAmount(hours, 'hour')}`
      : unitAmount(days, 'day');
  }
  const hours = Math.floor(minutes / 60);
  if (hours >= 1) {
    const rest = minutes - hours * 60;
    return rest
      ? `${unitAmount(hours, 'hour')} ${unitAmount(rest, 'minute')}`
      : unitAmount(hours, 'hour');
  }
  return unitAmount(minutes, 'minute');
}

/**
 * A length of time given in seconds, in the largest whole unit that says it
 * exactly: "12 hours", "30 days", "5 minutes". For a limit in a sentence,
 * where "720 hours" would read as a puzzle.
 */
export function durationOf(seconds: number): string {
  const long = (value: number, unit: 'day' | 'hour' | 'minute' | 'second') =>
    new Intl.NumberFormat(getLocale(), { style: 'unit', unit, unitDisplay: 'long' }).format(value);
  if (seconds > 0 && seconds % 86_400 === 0) return long(seconds / 86_400, 'day');
  if (seconds > 0 && seconds % 3600 === 0) return long(seconds / 3600, 'hour');
  if (seconds > 0 && seconds % 60 === 0) return long(seconds / 60, 'minute');
  return long(seconds, 'second');
}
