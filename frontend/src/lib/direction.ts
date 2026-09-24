/**
 * Reading direction, which is a function of the locale and nothing else.
 *
 * The browser answers it where it can (`Intl.Locale.prototype.getTextInfo`);
 * older engines fall back to the fixed list of right-to-left language subtags
 * below, matched on the primary subtag. The result is written to `<html dir>`,
 * which is what CSS logical properties respond to, and passed to Base UI's
 * `DirectionProvider`, which its popups and keyboard handling read instead of
 * the DOM, so the two must be given the same locale.
 */

export type Direction = 'ltr' | 'rtl';

/** Languages written right to left. */
const rtlLanguages = new Set(['ar', 'he', 'fa', 'ur', 'ps', 'sd', 'ug', 'yi']);

/** `Intl.Locale` as the newer engines have it; the method is not in lib.es2023. */
type LocaleWithTextInfo = Intl.Locale & { getTextInfo?: () => { direction?: string } };

/** The reading direction of `locale`, which may be any BCP 47 tag. */
export function directionFor(locale: string): Direction {
  try {
    const info = (new Intl.Locale(locale) as LocaleWithTextInfo).getTextInfo?.();
    if (info?.direction === 'rtl' || info?.direction === 'ltr') return info.direction;
  } catch {
    // An unparseable tag falls through to the list, which reads it as text.
  }
  const language = locale.toLowerCase().split(/[-_]/)[0];
  return rtlLanguages.has(language) ? 'rtl' : 'ltr';
}

/**
 * Writes the locale and its direction onto `<html>`, once at boot. Returns the
 * direction so a caller can hand the same value to `DirectionProvider`.
 */
export function applyDirection(locale: string): Direction {
  const direction = directionFor(locale);
  document.documentElement.dir = direction;
  document.documentElement.lang = locale;
  return direction;
}
