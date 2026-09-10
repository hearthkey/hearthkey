import { useSyncExternalStore } from 'react'

/** The signed-in user as the server describes them. */
export interface SessionUser {
  id: string
  email: string
  displayName: string
}

export interface Session {
  token: string
  expiresAt: string
  user: SessionUser
}

// The session lives in memory only, by design for this milestone: a page
// reload signs you out. When a cookie session arrives the same store backs it.
let current: Session | null = null
const listeners = new Set<() => void>()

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
