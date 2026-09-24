import { queryOptions } from '@tanstack/react-query';
import type { Session, SessionUser } from '../session';
import { api, base, post, send } from './client';

/**
 * Setup and login both answer with a session. `cookie: true` asks the server
 * to set it as an http-only cookie rather than return the token.
 */
export function setup(input: {
  email: string;
  password: string;
  firstName: string;
  lastName: string;
  /** Sent only where `setupTokenRequired` says the server asks for one. */
  setupToken?: string;
}) {
  return post<Session>(`${base}/setup`, { ...input, cookie: true });
}

/**
 * How the account may finish signing in: a passkey, a code from an
 * authenticator, or one of the ten recovery codes. The server names them in
 * the order it prefers, strongest first (P2 §6), and never names one the
 * account has not got.
 */
export type MfaMethod = 'passkey' | 'totp' | 'recovery';

/** The second step: a password went through, and something else is wanted
 * before a session exists. No cookie was set. */
export interface MfaRequired {
  mfaRequired: true;
  /** The challenge these five minutes belong to. It is not a session and
   * cannot be presented as one; it lives in component state alone and is
   * never written to a URL, history state, storage or a query cache. */
  mfaToken: string;
  methods: MfaMethod[];
  expiresIn: number;
}

/** Policy requires a second factor and this account has none: it sets one up
 * inside the sign-in and receives its session at the end of that (D06). */
export interface MfaEnrollmentRequired {
  mfaEnrollmentRequired: true;
  mfaToken: string;
  methods: MfaMethod[];
  expiresIn: number;
}

/**
 * One of the three shapes `POST /auth/login` answers with (P2 §6), and the
 * same three `POST /invitations/{token}:accept` answers with, which is why
 * both pages share the panels that finish them.
 */
export type LoginResult = Session | MfaRequired | MfaEnrollmentRequired;

export const isSession = (result: LoginResult): result is Session => 'user' in result;

export const isMfaRequired = (result: LoginResult): result is MfaRequired =>
  'mfaRequired' in result;

export const isMfaEnrollmentRequired = (result: LoginResult): result is MfaEnrollmentRequired =>
  'mfaEnrollmentRequired' in result;

export function login(input: { email: string; password: string }) {
  return post<LoginResult>(`${base}/auth/login`, { ...input, cookie: true });
}

/** Revokes this session, or every session of the account with `everywhere`. */
export function logout(everywhere = false) {
  return post<void>(`${base}/auth/logout`, everywhere ? { everywhere: true } : undefined);
}

export function changePassword(input: { currentPassword: string; newPassword: string }) {
  return send<void>('PUT', `${base}/auth/password`, input);
}

export interface Me extends SessionUser {
  type: 'user' | 'identity';
  name: string;
  tokenExpiresAt: string;
}

/**
 * A browser login started by the CLI, awaiting a decision. `label` is what
 * the terminal said about itself; `startedFrom` and `viewedFrom` are the
 * addresses the server saw the request and this page load come from.
 */
export interface CliLogin {
  id: string;
  label: string;
  startedFrom: string;
  viewedFrom: string;
  status: 'pending' | 'approved' | 'denied';
  createdAt: string;
  expiresAt: string;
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
