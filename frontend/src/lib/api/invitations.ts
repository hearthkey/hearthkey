import type { LoginResult } from './auth';
import { api, base, post } from './client';

/**
 * Who invited the person at this link and until when it works: enough to
 * greet them before they have typed anything. `GET /invitations/{token}`
 * answers `invitation_invalid` for a token that is used, superseded or
 * expired, worded the same as any other reason a link stopped working.
 */
export interface Invitation {
  email: string;
  invitedByName: string;
  expiresAt: string;
}

/**
 * Read once, in the invitation route's loader, and deliberately not through
 * React Query: the token would have to be part of the query key, and a query
 * cache outlives the page it was filled for. The loader's answer carries no
 * token and dies with the route match.
 */
export function getInvitation(token: string) {
  return api<Invitation>(`${base}/invitations/${encodeURIComponent(token)}`);
}

/**
 * A login result, exactly as `/auth/login` answers one (§6): a session when
 * the server has nothing more to ask, or the step the account must take
 * first. The three shapes and their guards live in `auth.ts`, and the panels
 * that finish the last two are shared with `/login`.
 */
export function acceptInvitation(
  token: string,
  input: { firstName: string; lastName: string; password: string },
) {
  return post<LoginResult>(`${base}/invitations/${encodeURIComponent(token)}:accept`, {
    ...input,
    cookie: true,
  });
}

/** Always answers with nothing to read: the same amount of work and the same
 * response whether or not the address has an account. */
export function forgotPassword(email: string) {
  return post<void>(`${base}/auth/password/forgot`, { email });
}

/** A token that is used, superseded, expired or never valid answers
 * `reset_token_invalid`: the same dead-link wording, never which reason. */
export function resetPassword(token: string, newPassword: string) {
  return post<void>(`${base}/auth/password/reset`, { token, newPassword });
}
