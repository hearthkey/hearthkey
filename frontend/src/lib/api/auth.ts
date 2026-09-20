import { queryOptions } from '@tanstack/react-query'
import type { Session, SessionUser } from '../session'
import { api, base, post, send } from './client'

/**
 * Setup and login both answer with a session. `cookie: true` asks the server
 * to set it as an http-only cookie rather than return the token.
 */
export function setup(input: {
  email: string
  password: string
  firstName: string
  lastName: string
}) {
  return post<Session>(`${base}/setup`, { ...input, cookie: true })
}

export function login(input: { email: string; password: string }) {
  return post<Session>(`${base}/auth/login`, { ...input, cookie: true })
}

/** Revokes this session, or every session of the account with `everywhere`. */
export function logout(everywhere = false) {
  return post<void>(`${base}/auth/logout`, everywhere ? { everywhere: true } : undefined)
}

export function changePassword(input: { currentPassword: string; newPassword: string }) {
  return send<void>('PUT', `${base}/auth/password`, input)
}

export interface Me extends SessionUser {
  type: 'user' | 'identity'
  name: string
  tokenExpiresAt: string
}

/**
 * A browser login started by the CLI, awaiting a decision. `label` is what
 * the terminal said about itself; `startedFrom` and `viewedFrom` are the
 * addresses the server saw the request and this page load come from.
 */
export interface CliLogin {
  id: string
  label: string
  startedFrom: string
  viewedFrom: string
  status: 'pending' | 'approved' | 'denied'
  createdAt: string
  expiresAt: string
}

export const cliLoginQueryOptions = (id: string) =>
  queryOptions({
    queryKey: ['cli-login', id],
    queryFn: () => api<CliLogin>(`${base}/auth/cli/${encodeURIComponent(id)}`),
    retry: false,
  })

/**
 * Approves with the code the CLI printed. The server issues the CLI its
 * session and keeps it for the CLI to poll; nothing comes back here.
 */
export function approveCliLogin(id: string, userCode: string) {
  return post<void>(`${base}/auth/cli/${encodeURIComponent(id)}/approve`, { userCode })
}

export function denyCliLogin(id: string) {
  return post<void>(`${base}/auth/cli/${encodeURIComponent(id)}/deny`)
}
