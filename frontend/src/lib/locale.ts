import { getLocale, locales, setLocale } from '@/paraglide/runtime';
import type { Locale } from '@/paraglide/runtime';

/**
 * Every shipped locale under its own name, so someone who reads only that
 * language can find it. A locale's own name is never translated: "Deutsch"
 * reads as "Deutsch" from an English screen too. en-XA is the generated
 * pseudolocale for layout checks and never reaches a production build's
 * picker (`pickableLocales` below).
 */
export const localeNames: Record<Locale, string> = {
  en: 'English',
  'en-XA': 'Pseudolocale',
};

export const pickableLocales = locales.filter((l) => l !== 'en-XA' || !import.meta.env.PROD);

function isLocale(value: string): value is Locale {
  return (locales as readonly string[]).includes(value);
}

/**
 * Applied once a session is restored (`guard.ts`): `users.locale` on the
 * server wins over whatever a previous visitor left in this browser's
 * `localStorage` (D05). `reload: false` updates the strategy's storage
 * without navigating, which is right here because this runs before the route
 * tree has rendered anything for `getLocale()` to have gotten wrong yet.
 * A locale this build does not ship, or none recorded server-side, changes
 * nothing: the browser's own choice, or the base locale, keeps deciding.
 */
export function applyServerLocale(locale: string | null) {
  if (locale && isLocale(locale) && locale !== getLocale()) {
    void setLocale(locale, { reload: false });
  }
}
