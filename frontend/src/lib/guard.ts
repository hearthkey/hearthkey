import { redirect } from '@tanstack/react-router'
import { api, type Me } from './api'
import { clearSession, getSession, setSession } from './session'

let verified: Promise<void> | null = null

/**
 * Checks a session restored from storage against the server once per page
 * load, so an expired or revoked token is dropped before any page relies on
 * it. Sessions created in this page load are already known good.
 */
export function verifyStoredSession(): Promise<void> {
  if (!verified) {
    verified = (async () => {
      const session = getSession()
      if (!session) return
      try {
        const me = await api<Me>('/api/v1/auth/me')
        setSession({
          ...session,
          expiresAt: me.tokenExpiresAt,
          user: { id: me.id, email: me.email, displayName: me.displayName },
        })
      } catch {
        // api() already cleared the session on a 401; a network error keeps
        // it, and the next request will report the problem in context.
      }
    })()
  }
  return verified
}

/**
 * For a route's beforeLoad: sends a signed-out visitor to the sign-in page
 * and brings them back here afterwards.
 */
export async function requireSession(href: string) {
  await verifyStoredSession()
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

/** Forget the session locally, whatever the server thinks. */
export function forgetSession() {
  verified = null
  clearSession()
}
