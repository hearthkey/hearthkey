import '@testing-library/jest-dom/vitest';
import { afterEach } from 'vitest';
import { cleanup, configure } from '@testing-library/react';
import { overwriteGetLocale } from '@/paraglide/runtime';

// The route tests query by visible English, as a person reading the page
// would. Pinning the locale keeps them independent of the machine's languages
// and of anything a previous test left in localStorage; a test that wants
// another locale sets it itself and puts this one back.
overwriteGetLocale(() => 'en');

// findBy* and waitFor default to a 1000ms timeout, which flakes under load;
// give async queries more room before they give up.
configure({ asyncUtilTimeout: 5000 });

afterEach(() => cleanup());

// jsdom lacks a few layout and pointer APIs the Base UI primitives touch.
if (typeof window !== 'undefined') {
  class ResizeObserverStub {
    observe() {}
    unobserve() {}
    disconnect() {}
  }
  window.ResizeObserver ??= ResizeObserverStub as unknown as typeof ResizeObserver;
  window.matchMedia ??= ((query: string) =>
    ({
      matches: false,
      media: query,
      onchange: null,
      addListener() {},
      removeListener() {},
      addEventListener() {},
      removeEventListener() {},
      dispatchEvent: () => false,
    }) as MediaQueryList) as typeof window.matchMedia;
  Element.prototype.scrollIntoView ??= () => {};
  Element.prototype.hasPointerCapture ??= () => false;
  Element.prototype.setPointerCapture ??= () => {};
  Element.prototype.releasePointerCapture ??= () => {};

  // jsdom draws nothing: its getContext('2d') logs "not implemented" and
  // answers null, and toBlob throws. A context that accepts the calls and a
  // toBlob that answers a small JPEG let the photo cropper's save path run
  // here exactly as it does in a browser; what the pixels are is the
  // browser's business and no test asserts on them.
  const context2d = {
    fillStyle: '',
    imageSmoothingEnabled: true,
    imageSmoothingQuality: 'high',
    fillRect() {},
    drawImage() {},
  } as unknown as CanvasRenderingContext2D;
  HTMLCanvasElement.prototype.getContext = ((kind: string) =>
    kind === '2d' ? context2d : null) as typeof HTMLCanvasElement.prototype.getContext;
  HTMLCanvasElement.prototype.toBlob = function toBlob(
    callback: BlobCallback,
    type?: string,
  ): void {
    callback(new Blob([new Uint8Array([0xff, 0xd8, 0xff])], { type: type ?? 'image/png' }));
  };
}
