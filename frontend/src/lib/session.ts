import { useSyncExternalStore } from 'react'

/** The signed-in user as the server describes them. `displayName` is derived
 * from the two names by the server. */
export interface SessionUser {
  id: string
  email: string
  firstName: string
  lastName: string
  displayName: string
}

/** Who is signed in. The credential itself is an http-only cookie the browser
 * holds and sends by itself; script never sees it, so nothing here needs to
 * be persisted. Restored once per page load by asking the server (guard.ts). */
export interface Session {
  expiresAt: string
  user: SessionUser
}

const listeners = new Set<() => void>()
let current: Session | null = null

export function getSession(): Session | null {
  return current
}

export function setSession(session: Session | null) {
  current = session
  for (const listener of listeners) listener()
}

export function clearSession() {
  setSession(null)
}

function subscribe(listener: () => void) {
  listeners.add(listener)
  return () => listeners.delete(listener)
}

/** Re-renders when the session changes. */
export function useSession(): Session | null {
  return useSyncExternalStore(subscribe, getSession, getSession)
}

/** The display name, falling back to the email. */
export function userLabel(user: SessionUser): string {
  return user.displayName || user.email
}
