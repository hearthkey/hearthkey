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

// The session is kept in localStorage so a reload or a new tab stays signed
// in, matching the server's 12-hour sliding sessions. (The milestone plan
// chose memory only; that was reversed after use, ahead of a cookie session.) It is verified against
// the server once per page load (see guard.ts) and dropped on any 401. An
// http-only cookie is the eventual replacement; the same store will back it.
const storageKey = 'hearthkey.session'
const listeners = new Set<() => void>()
let current: Session | null = readStored()

function readStored(): Session | null {
  try {
    const raw = localStorage.getItem(storageKey)
    if (!raw) return null
    const parsed = JSON.parse(raw) as Partial<Session>
    if (typeof parsed.token !== 'string' || !parsed.user || typeof parsed.user.email !== 'string') {
      return null
    }
    return parsed as Session
  } catch {
    return null
  }
}

function writeStored(session: Session | null) {
  try {
    if (session) localStorage.setItem(storageKey, JSON.stringify(session))
    else localStorage.removeItem(storageKey)
  } catch {
    // Storage may be unavailable (private mode, quota); the in-memory copy still works.
  }
}

export function getSession(): Session | null {
  return current
}

export function setSession(session: Session | null) {
  current = session
  writeStored(session)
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
