import { queryOptions } from '@tanstack/react-query'
import { api, base, send } from './client'

// The signed-in person's own page (D05): profile, sign-in, sessions,
// preferences and their own read-only access. Security (two-step
// verification, passkeys, recovery codes) is a placeholder here until TF-12.

export interface AccountMfa {
  totp: boolean
  passkeys: number
}

/** The caller's own record, a trimmed projection of the admin `User` shape
 * (P2 §3) to the fields this page shows. */
export interface AccountUser {
  id: string
  email: string
  firstName: string
  lastName: string
  displayName: string
  name: string
  photoUrl: string | null
  instanceRole: 'admin' | 'member'
  mfa: AccountMfa
}

export interface AccountGroup {
  id: string
  slug: string
  name: string
}

export interface AccountRoleAssignment {
  role: string
  temporaryAccessEndTime: string | null
}

export interface AccountProjectAccess {
  id: string
  slug: string
  name: string
  /** Group slugs the access comes through; empty when it is direct. */
  viaGroups: string[]
  roles: AccountRoleAssignment[]
}

export interface PendingEmail {
  email: string
  expiresAt: string
}

export interface Account {
  user: AccountUser
  locale: string | null
  pendingEmail: PendingEmail | null
  passwordChangedAt: string
  groups: AccountGroup[]
  projects: AccountProjectAccess[]
}

export const accountKey = ['account']

export const accountQueryOptions = queryOptions({
  queryKey: accountKey,
  queryFn: () => api<Account>(`${base}/account`),
})

/** Returns the same shape as `GET /account` (P2 §4). An empty string clears
 * `displayName` or `locale`; omitting a field leaves it as it was. */
export function updateAccount(input: {
  firstName?: string
  lastName?: string
  displayName?: string
  locale?: string
}) {
  return send<Account>('PATCH', `${base}/account`, input)
}

/**
 * The one route in this file that does not send JSON: the image bytes
 * themselves, with the content type the file reports. `api()` still parses
 * the JSON result and words a non-2xx response the same way as everywhere
 * else, since only the request body is different.
 */
export function uploadAccountPhoto(file: File) {
  return api<{ photoUrl: string }>(`${base}/account/photo`, {
    method: 'PUT',
    body: file,
    headers: { 'Content-Type': file.type },
  })
}

export function deleteAccountPhoto() {
  return send<void>('DELETE', `${base}/account/photo`)
}

export function changeEmail(input: { newEmail: string; currentPassword: string }) {
  return send<{ pendingEmail: PendingEmail }>('POST', `${base}/account/email`, input)
}

export function cancelEmailChange() {
  return send<void>('DELETE', `${base}/account/email`)
}

/** A token that is used, superseded or expired answers `email_change_invalid`,
 * the same dead-link wording every other single-use link uses. */
export function confirmEmailChange(token: string) {
  return send<void>('POST', `${base}/account/email:confirm`, { token })
}

/**
 * One live session, or a CLI login nobody has approved yet (`pending: true`,
 * `kind: "cli"`, `lastUsedAt: null`, no token behind it, listed after the
 * live ones) — P2 §4 folds both into this one list rather than a route of
 * their own. A pending row belongs to nobody in particular until it is
 * approved, so it is denied by id alone (`denyCliLogin` in `auth.ts`,
 * `POST /auth/cli/{id}/deny`), never revoked.
 */
export interface AccountSession {
  id: string
  kind: 'browser' | 'cli'
  label: string
  userAgent: string
  createdFrom: string
  authMethods: string[]
  current: boolean
  pending: boolean
  createdAt: string
  lastUsedAt: string | null
  expiresAt: string
}

export const accountSessionsKey = ['account', 'sessions']

export const accountSessionsQueryOptions = queryOptions({
  queryKey: accountSessionsKey,
  queryFn: () =>
    api<{ sessions: AccountSession[] }>(`${base}/account/sessions`).then((r) => r.sessions),
})

/** Revoking the caller's own current session is allowed (it signs this
 * device out); the page never offers that button, since Sign out already
 * does it (D05, M5.2). */
export function revokeSession(id: string) {
  return send<void>('DELETE', `${base}/account/sessions/${encodeURIComponent(id)}`)
}

export function revokeOtherSessions() {
  return send<{ revoked: number }>('POST', `${base}/account/sessions:revoke-others`)
}
