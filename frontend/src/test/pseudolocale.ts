/**
 * The pseudolocale check, for a route test outside `routes/pseudolocale.test.tsx`
 * (the enterprise pages carry their own). Under en-XA every letter the
 * catalogue owns is accented, so a plain English sentence still on screen is
 * a sentence that never reached messages/en.json; prose that arrives through
 * a prop (aria-label, placeholder, title) is read off the DOM as well.
 */
import { expect } from 'vitest';
import en from '../../messages/en.json';

/** The runs of text a message owns, with its parameters and tags taken out. */
function literals(message: unknown): string[] {
  if (typeof message === 'string') return message.split(/\{[^}]*\}|<[^>]*>/);
  if (Array.isArray(message)) {
    return message.flatMap((variant: { match: Record<string, string> }) =>
      Object.values(variant.match).flatMap(literals),
    );
  }
  return [];
}

/** Every English sentence long enough to be prose rather than a label. */
const englishSentences = Object.entries(en)
  .filter(([key]) => key !== '$schema')
  .flatMap(([, message]) => literals(message))
  .map((s) => s.trim())
  .filter((s) => s.length >= 12 && s.includes(' ') && /^[\x20-\x7e]+$/.test(s));

/** Everything a person can read on the page: its text, and its prose props. */
function readable(): string {
  const root = document.body;
  const attributes = [...root.querySelectorAll('[aria-label],[placeholder],[title]')].flatMap(
    (el) => ['aria-label', 'placeholder', 'title'].map((name) => el.getAttribute(name) ?? ''),
  );
  return [root.textContent ?? '', ...attributes].join('\n');
}

/** The page shows catalogue text, and none of it is English that escaped. */
export function expectNoEnglish() {
  const text = readable();
  expect(text).toMatch(/\[[^\]]*[À-ӿ]/);
  const escaped = englishSentences.filter((sentence) => text.includes(sentence));
  expect(escaped).toEqual([]);
}
