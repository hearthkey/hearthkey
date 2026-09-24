import { useSyncExternalStore } from 'react';

/** The signed-in user as the server describes them. `displayName` is empty
 * unless something set one; `userLabel` is the rule for what to show. */
export interface SessionUser {
  id: string;
  email: string;
  firstName: string;
  lastName: string;
  displayName: string;
  /** Instance-wide standing: `admin` sees the Administration section. */
  instanceRole: 'admin' | 'member';
  /** Where to fetch this person's photo, or null when they have none. */
  photoUrl: string | null;
  /** `users.locale`: null until the account page sets one (`applyServerLocale`). */
  locale: string | null;
  /**
   * Whether this person may create a project: an instance admin, or the holder
   * of a live instance privilege. The server resolves it; nothing here works
   * it out from roles or privileges.
   */
  canCreateProjects: boolean;
}

/** Who is signed in. The credential itself is an http-only cookie the browser
 * holds and sends by itself; script never sees it, so nothing here needs to
 * be persisted. Restored once per page load by asking the server (guard.ts). */
export interface Session {
  expiresAt: string;
  user: SessionUser;
}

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
