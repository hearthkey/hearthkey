import '@testing-library/jest-dom/vitest'
import { afterEach } from 'vitest'
import { cleanup, configure } from '@testing-library/react'
import { overwriteGetLocale } from '@/paraglide/runtime'

// The route tests query by visible English, as a person reading the page
// would. Pinning the locale keeps them independent of the machine's languages
// and of anything a previous test left in localStorage; a test that wants
// another locale sets it itself and puts this one back.
overwriteGetLocale(() => 'en')

// findBy* and waitFor default to a 1000ms timeout, which flakes under load;
// give async queries more room before they give up.
configure({ asyncUtilTimeout: 5000 })

afterEach(() => cleanup())

// jsdom lacks a few layout and pointer APIs the Base UI primitives touch.
if (typeof window !== 'undefined') {
  class ResizeObserverStub {
    observe() {}
    unobserve() {}
    disconnect() {}
  }
  window.ResizeObserver ??= ResizeObserverStub as unknown as typeof ResizeObserver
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
    }) as MediaQueryList) as typeof window.matchMedia
  Element.prototype.scrollIntoView ??= () => {}
  Element.prototype.hasPointerCapture ??= () => false
  Element.prototype.setPointerCapture ??= () => {}
  Element.prototype.releasePointerCapture ??= () => {}
}
