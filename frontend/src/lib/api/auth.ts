import { queryOptions } from '@tanstack/react-query';
import { api, base, post, send } from './client';
import type {
  ChangePasswordRequest,
  CliLogin,
  IssuedSession,
  LoginRequest,
  LoginResult,
  Me,
  MfaEnrollmentRequired,
  MfaRequired,
  SetupRequest,
} from './types';

/**
 * Setup and login both answer with a session. `cookie: true` asks the server
 * to set it as an http-only cookie rather than return the token.
 */
/** `GET /auth/me`: who this session is and how it signed in. */
export const meQueryOptions = queryOptions({
  queryKey: ['auth', 'me'],
  queryFn: () => api<Me>(`${base}/auth/me`),
});

/** Whether the session signed in with a second step, not only a password. */
export const tookSecondStep = (me: Pick<Me, 'authMethods'>) =>
  me.authMethods.some((method) => method !== 'pwd');

export function setup(input: SetupRequest) {
  return post<IssuedSession>(`${base}/setup`, { ...input, cookie: true });
}

export const isSession = (result: LoginResult): result is IssuedSession => 'user' in result;

export const isMfaRequired = (result: LoginResult): result is MfaRequired =>
  'mfaRequired' in result;

export const isMfaEnrollmentRequired = (result: LoginResult): result is MfaEnrollmentRequired =>
  'mfaEnrollmentRequired' in result;

export function login(input: LoginRequest) {
  return post<LoginResult>(`${base}/auth/login`, { ...input, cookie: true });
}

/** Revokes this session, or every session of the account with `everywhere`. */
export function logout(everywhere = false) {
  return post<void>(`${base}/auth/logout`, everywhere ? { everywhere: true } : undefined);
}

export function changePassword(input: ChangePasswordRequest) {
  return send<void>('PUT', `${base}/auth/password`, input);
}

export const cliLoginQueryOptions = (id: string) =>
  queryOptions({
    queryKey: ['cli-login', id],
    queryFn: () => api<CliLogin>(`${base}/auth/cli/${encodeURIComponent(id)}`),
    retry: false,
  });

/**
 * Approves with the code the CLI printed. The server issues the CLI its
 * session and keeps it for the CLI to poll; nothing comes back here.
 */
export function approveCliLogin(id: string, userCode: string) {
  return post<void>(`${base}/auth/cli/${encodeURIComponent(id)}/approve`, { userCode });
}

export function denyCliLogin(id: string) {
  return post<void>(`${base}/auth/cli/${encodeURIComponent(id)}/deny`);
}
