import { useSyncExternalStore } from 'react';
import type { Session, SessionUser } from './api/types';

const listeners = new Set<() => void>();
let current: Session | null = null;

export function getSession(): Session | null {
  return current;
}

export function setSession(session: Session | null) {
  current = session;
  for (const listener of listeners) listener();
}

export function clearSession() {
  setSession(null);
}

function subscribe(listener: () => void) {
  listeners.add(listener);
  return () => listeners.delete(listener);
}

/** Re-renders when the session changes. */
export function useSession(): Session | null {
  return useSyncExternalStore(subscribe, getSession, getSession);
}

/**
 * What to call the user, the same rule the server applies: the display name
 * when one is set, else first and last name, and the email only if a legacy
 * row has neither. Takes the four name fields alone, so `/account`'s own
 * `AccountUser` (api/account.ts) can use it too without becoming a `SessionUser`.
 */
export function userLabel(
  user: Pick<SessionUser, 'displayName' | 'firstName' | 'lastName' | 'email'>,
): string {
  return user.displayName || `${user.firstName} ${user.lastName}`.trim() || user.email;
}
