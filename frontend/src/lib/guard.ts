import { redirect } from '@tanstack/react-router'
import { api, type Me } from './api'
import { applyServerLocale } from './locale'
import { clearSession, getSession, setSession } from './session'

let restored: Promise<void> | null = null

/**
 * Asks the server who the session cookie belongs to, once per page load.
 * Script cannot see the cookie, so this is the only way to know whether
 * someone is signed in; a 401 simply means nobody is.
 */
export function restoreSession(): Promise<void> {
  if (!restored) {
    restored = (async () => {
      try {
        const me = await api<Me>('/api/v1/auth/me')
        setSession({
          expiresAt: me.tokenExpiresAt,
          user: {
            id: me.id,
            email: me.email,
            firstName: me.firstName,
            lastName: me.lastName,
            displayName: me.displayName,
            instanceRole: me.instanceRole,
            photoUrl: me.photoUrl,
            locale: me.locale,
            canCreateProjects: me.canCreateProjects,
          },
        })
        applyServerLocale(me.locale)
      } catch {
        // 401: no session. A network error also leaves the visitor signed
        // out; the next request will report the problem in context.
      }
    })()
  }
  return restored
}

/**
 * For a route's beforeLoad: sends a signed-out visitor to the sign-in page
 * and brings them back here afterwards.
 */
export async function requireSession(href: string) {
  await restoreSession()
  if (!getSession()) {
    throw redirect({ to: '/login', search: { redirect: href } })
  }
}

/**
 * For an administration route: someone who is not an instance admin is sent
 * back to where they came in. The server refuses them either way; this keeps
 * the address bar from promising a page that cannot load.
 */
export async function requireInstanceAdmin(href: string) {
  await requireSession(href)
  if (getSession()?.user.instanceRole !== 'admin') {
    throw redirect({ to: '/', replace: true })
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
  restored = null
  clearSession()
}

/**
 * A single-use link (an invitation, a password reset) carries its token in
 * the path. Once a route has read it, this drops it from the address bar and
 * from the browser's history in one step: `replaceState`, never `pushState`,
 * so Back does not return to a URL that still has it. This bypasses the
 * router's own history on purpose, so it neither re-matches the route nor
 * refetches; the router keeps whatever it already loaded under the real path.
 */
export function forgetLinkToken(basePath: string) {
  window.history.replaceState(window.history.state, '', basePath)
}
