import { queryOptions } from '@tanstack/react-query'
import { clearSession, getSession, type Session, type SessionUser } from './session'

/** Non-2xx response from the server, carrying its JSON error envelope when present. */
export class ApiError extends Error {
  constructor(
    public readonly status: number,
    public readonly code: string,
    message: string,
  ) {
    super(message)
    this.name = 'ApiError'
  }
}

interface ErrorEnvelope {
  error?: { code?: string; message?: string }
}

/**
 * fetch wrapper for the Hearthkey API. Relative paths are proxied to the
 * backend in dev. The session token is attached when one is held; a 401 on
 * such a request clears it, since the server has stopped honouring it.
 */
export async function api<T>(path: string, init?: RequestInit): Promise<T> {
  const session = getSession()
  const headers: Record<string, string> = {
    Accept: 'application/json',
    'Content-Type': 'application/json',
    ...(init?.headers as Record<string, string> | undefined),
  }
  if (session && !('Authorization' in headers)) {
    headers.Authorization = `Bearer ${session.token}`
  }
  const res = await fetch(path, { ...init, headers })
  if (!res.ok) {
    let envelope: ErrorEnvelope = {}
    try {
      envelope = (await res.json()) as ErrorEnvelope
    } catch {
      // body was not JSON
    }
    if (res.status === 401 && session && headers.Authorization === `Bearer ${session.token}`) {
      clearSession()
    }
    throw new ApiError(
      res.status,
      envelope.error?.code ?? 'http_error',
      envelope.error?.message ?? res.statusText,
    )
  }
  if (res.status === 204) return undefined as T
  return (await res.json()) as T
}

function post<T>(path: string, body?: unknown): Promise<T> {
  return api<T>(path, {
    method: 'POST',
    body: body === undefined ? undefined : JSON.stringify(body),
  })
}

export interface ServerStatus {
  name: string
  version: string
  commit: string
  date: string
  uptime: string
  database: 'ok' | 'unavailable'
  /** Bundled web UI version, 'none' when the server was built without one. */
  ui: string
  /** Where the web UI is served when it is not the API origin. */
  webUrl?: string
  /** True until the admin account exists. */
  setupRequired: boolean
  dataKeyVersion: number
}

export const statusQueryOptions = queryOptions({
  queryKey: ['status'],
  queryFn: () => api<ServerStatus>('/api/v1/status'),
  refetchInterval: 15_000,
})

/** Setup and login both answer with a session. */
export function setup(input: { email: string; password: string; displayName: string }) {
  return post<Session>('/api/v1/setup', input)
}

export function login(input: { email: string; password: string }) {
  return post<Session>('/api/v1/auth/login', input)
}

export function logout() {
  return post<void>('/api/v1/auth/logout')
}

export interface Me extends SessionUser {
  type: 'user' | 'identity'
  name: string
  tokenExpiresAt: string
}

export const meQueryOptions = queryOptions({
  queryKey: ['me'],
  queryFn: () => api<Me>('/api/v1/auth/me'),
})

/** A browser login started by the CLI, awaiting a decision. */
export interface CliLogin {
  id: string
  label: string
  status: 'pending' | 'approved' | 'denied'
  createdAt: string
  expiresAt: string
}

export const cliLoginQueryOptions = (id: string) =>
  queryOptions({
    queryKey: ['cli-login', id],
    queryFn: () => api<CliLogin>(`/api/v1/auth/cli/${encodeURIComponent(id)}`),
    retry: false,
  })

export function approveCliLogin(id: string) {
  return post<Session>(`/api/v1/auth/cli/${encodeURIComponent(id)}/approve`)
}

export function denyCliLogin(id: string) {
  return post<void>(`/api/v1/auth/cli/${encodeURIComponent(id)}/deny`)
}

/**
 * Hands an approved session to the CLI waiting on its local port. Resolves
 * true when the CLI accepted it; false when it could not be reached, in which
 * case the CLI will collect the session from the server on its own.
 */
export async function deliverToCli(port: number, id: string, token: string): Promise<boolean> {
  try {
    const res = await fetch(`http://127.0.0.1:${port}/callback`, {
      method: 'POST',
      mode: 'cors',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ id, token }),
      signal: AbortSignal.timeout(4_000),
    })
    return res.ok
  } catch {
    return false
  }
}
