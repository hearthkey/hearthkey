import { queryOptions } from '@tanstack/react-query'
import type { Session } from '../session'
import { api, base, post } from './client'

/**
 * Who invited the person at this link and until when it works: enough to
 * greet them before they have typed anything. `GET /invitations/{token}`
 * answers `invitation_invalid` for a token that is used, superseded or
 * expired, worded the same as any other reason a link stopped working.
 */
export interface Invitation {
  email: string
  invitedByName: string
  expiresAt: string
}

export const invitationQueryOptions = (token: string) =>
  queryOptions({
    queryKey: ['invitation', token],
    queryFn: () => api<Invitation>(`${base}/invitations/${encodeURIComponent(token)}`),
    retry: false,
  })

/**
 * A login result, as `/auth/login` returns one (§6): a session when the
 * server has nothing more to ask, or a step the account must take first.
 * Only the plain session is handled here; sharing the MFA steps with
 * `/login` is `TF-13`'s job once that route has them.
 */
export type AcceptInvitationResult =
  Session | { mfaRequired: true } | { mfaEnrollmentRequired: true }

export function isSession(result: AcceptInvitationResult): result is Session {
  return 'user' in result
}

export function acceptInvitation(
  token: string,
  input: { firstName: string; lastName: string; password: string },
) {
  return post<AcceptInvitationResult>(`${base}/invitations/${encodeURIComponent(token)}:accept`, {
    ...input,
    cookie: true,
  })
}

/** Always answers with nothing to read: the same amount of work and the same
 * response whether or not the address has an account. */
export function forgotPassword(email: string) {
  return post<void>(`${base}/auth/password/forgot`, { email })
}

/** A token that is used, superseded, expired or never valid answers
 * `reset_token_invalid`: the same dead-link wording, never which reason. */
export function resetPassword(token: string, newPassword: string) {
  return post<void>(`${base}/auth/password/reset`, { token, newPassword })
}
