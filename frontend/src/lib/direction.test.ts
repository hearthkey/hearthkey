// @vitest-environment jsdom
// jsdom, not node: applyDirection writes to <html>.
import { afterEach, describe, expect, it } from 'vitest';
import { applyDirection, directionFor } from './direction';

describe('directionFor', () => {
  it('reads left to right languages', () => {
    for (const tag of ['en', 'en-US', 'de', 'fr-CA', 'ja', 'en-XA']) {
      expect(directionFor(tag)).toBe('ltr');
    }
  });

  it('reads right to left languages', () => {
    for (const tag of ['ar', 'he', 'fa', 'ur', 'ps', 'sd', 'ug', 'yi']) {
      expect(directionFor(tag)).toBe('rtl');
    }
  });

  it('matches on the primary subtag, whatever follows it', () => {
    expect(directionFor('ar-EG')).toBe('rtl');
    expect(directionFor('he-IL')).toBe('rtl');
    expect(directionFor('AR-eg')).toBe('rtl');
    expect(directionFor('ar_EG')).toBe('rtl');
  });

  it('falls back to the list when the engine has no text info', () => {
    const proto = Intl.Locale.prototype as unknown as { getTextInfo?: unknown };
    const had = Object.prototype.hasOwnProperty.call(proto, 'getTextInfo');
    const original = proto.getTextInfo;
    delete proto.getTextInfo;
    try {
      expect(directionFor('ar-EG')).toBe('rtl');
      expect(directionFor('en-GB')).toBe('ltr');
    } finally {
      if (had) proto.getTextInfo = original;
    }
  });

  it('treats an unparseable tag as left to right', () => {
    expect(directionFor('not a locale')).toBe('ltr');
    expect(directionFor('')).toBe('ltr');
  });
});

describe('applyDirection', () => {
  afterEach(() => {
    document.documentElement.removeAttribute('dir');
    document.documentElement.removeAttribute('lang');
  });

  it('writes dir and lang onto the document element', () => {
    expect(applyDirection('en')).toBe('ltr');
    expect(document.documentElement.dir).toBe('ltr');
    expect(document.documentElement.lang).toBe('en');

    expect(applyDirection('ar-EG')).toBe('rtl');
    expect(document.documentElement.dir).toBe('rtl');
    expect(document.documentElement.lang).toBe('ar-EG');
  });
});
