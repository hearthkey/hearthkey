import { redirect } from '@tanstack/react-router'
import { getSession } from './session'

/**
 * For a route's beforeLoad: sends a signed-out visitor to the sign-in page
 * and brings them back here afterwards.
 */
export function requireSession(href: string) {
  if (!getSession()) {
    throw redirect({ to: '/login', search: { redirect: href } })
  }
}

/** Only in-app paths may be used as a post-login destination. */
export function safeRedirect(value: unknown): string | undefined {
  if (typeof value !== 'string' || !value.startsWith('/') || value.startsWith('//'))
    return undefined
  return value
}
