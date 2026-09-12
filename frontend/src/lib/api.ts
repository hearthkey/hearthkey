import { queryOptions } from '@tanstack/react-query'
import { clearSession, type Session, type SessionUser } from './session'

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
 * backend in dev. The browser attaches the http-only session cookie itself;
 * a 401 that says the session is gone clears what we remember of it.
 */
export async function api<T>(path: string, init?: RequestInit): Promise<T> {
  const headers: Record<string, string> = {
    Accept: 'application/json',
    'Content-Type': 'application/json',
    ...(init?.headers as Record<string, string> | undefined),
  }
  const res = await fetch(path, { credentials: 'same-origin', ...init, headers })
  if (!res.ok) {
    let envelope: ErrorEnvelope = {}
    try {
      envelope = (await res.json()) as ErrorEnvelope
    } catch {
      // body was not JSON
    }
    if (res.status === 401 && envelope.error?.code === 'unauthorized') {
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

function send<T>(method: string, path: string, body?: unknown): Promise<T> {
  return api<T>(path, { method, body: body === undefined ? undefined : JSON.stringify(body) })
}

const post = <T>(path: string, body?: unknown) => send<T>('POST', path, body)

/** A readable message for any failure, with the server's codes translated. */
export function describeError(error: unknown, fallback = 'Something went wrong.'): string {
  if (error instanceof ApiError) {
    switch (error.code) {
      case 'invalid_credentials':
        return 'That email and password do not match.'
      case 'rate_limited':
        return 'Too many attempts. Wait a minute and try again.'
      case 'setup_complete':
        return 'The admin account already exists. Sign in instead.'
      case 'unauthorized':
        return 'Your session has ended. Sign in again.'
      case 'conflict':
        return error.message
      default:
        return error.message || fallback
    }
  }
  if (error instanceof TypeError) return 'The server could not be reached.'
  return error instanceof Error ? error.message : fallback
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

/**
 * Setup and login both answer with a session. `cookie: true` asks the server
 * to set it as an http-only cookie rather than return the token.
 */
export function setup(input: { email: string; password: string; displayName: string }) {
  return post<Session>('/api/v1/setup', { ...input, cookie: true })
}

export function login(input: { email: string; password: string }) {
  return post<Session>('/api/v1/auth/login', { ...input, cookie: true })
}

/** Revokes this session, or every session of the account with `everywhere`. */
export function logout(everywhere = false) {
  return post<void>('/api/v1/auth/logout', everywhere ? { everywhere: true } : undefined)
}

export function changePassword(input: { currentPassword: string; newPassword: string }) {
  return send<void>('PUT', '/api/v1/auth/password', input)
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

/** The CLI's own session: this one is handed over as a token on purpose. */
export interface CliSession extends Session {
  token: string
}

export function approveCliLogin(id: string) {
  return post<CliSession>(`/api/v1/auth/cli/${encodeURIComponent(id)}/approve`)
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

// Secrets. Values are only ever fetched one at a time, on request; the list
// never carries them.

export interface Secret {
  key: string
  comment: string
  version: number
  createdAt: string
  updatedAt: string
}

export interface SecretList {
  secrets: Secret[]
  limit: number
  truncated: boolean
}

export interface Principal {
  type: 'user' | 'identity'
  id: string
}

export interface SecretValue extends Secret {
  value: string
  currentVersion: number
  createdBy: Principal
  versionAt: string
}

export interface SecretVersion {
  version: number
  createdBy: Principal
  createdByName: string
  createdAt: string
}

export interface SecretHistory {
  key: string
  currentVersion: number
  versions: SecretVersion[]
}

/** Keys travel percent-encoded so a slash in a key is never a path separator. */
const secretPath = (key: string) => `/api/v1/secrets/${encodeURIComponent(key)}`

export const secretsQueryOptions = queryOptions({
  queryKey: ['secrets'],
  queryFn: () => api<SecretList>('/api/v1/secrets'),
})

/** One version's value; not kept around once the component that asked is gone. */
export const secretValueQueryOptions = (key: string, version = 0) =>
  queryOptions({
    queryKey: ['secret-value', key, version],
    queryFn: () => api<SecretValue>(secretPath(key) + (version > 0 ? `?version=${version}` : '')),
    staleTime: 0,
    gcTime: 0,
    retry: false,
  })

export const secretHistoryQueryOptions = (key: string) =>
  queryOptions({
    queryKey: ['secret-history', key],
    queryFn: () => api<SecretHistory>(secretPath(key) + '/versions'),
  })

export function getSecretValue(key: string, version = 0) {
  return api<SecretValue>(secretPath(key) + (version > 0 ? `?version=${version}` : ''))
}

/** Create or update. A missing comment keeps the existing one. */
export function putSecret(key: string, input: { value: string; comment?: string }) {
  return send<Secret>('PUT', secretPath(key), input)
}

export function deleteSecret(key: string) {
  return send<void>('DELETE', secretPath(key))
}

/** The key grammar the server enforces, for feedback before a request. */
export const keyPattern = /^[A-Za-z0-9_][A-Za-z0-9_.-]*(\/[A-Za-z0-9_][A-Za-z0-9_.-]*)*$/
export const maxKeyLength = 256

// Machine identities.

export interface Identity {
  id: string
  name: string
  clientId: string
  allowPatterns: string[]
  lastLoginAt: string | null
  createdAt: string
  updatedAt: string
}

/** Returned by create and rotate: the only time the secret is readable. */
export interface IdentityCredentials extends Identity {
  clientSecret: string
}

export const identitiesQueryOptions = queryOptions({
  queryKey: ['identities'],
  queryFn: () => api<{ identities: Identity[] }>('/api/v1/identities').then((r) => r.identities),
})

const identityPath = (id: string) => `/api/v1/identities/${encodeURIComponent(id)}`

export function createIdentity(input: { name: string; allowPatterns: string[] }) {
  return post<IdentityCredentials>('/api/v1/identities', input)
}

export function updateIdentity(id: string, input: { name?: string; allowPatterns?: string[] }) {
  return send<Identity>('PATCH', identityPath(id), input)
}

export function rotateIdentity(id: string) {
  return post<IdentityCredentials>(identityPath(id) + '/rotate')
}

export function deleteIdentity(id: string) {
  return send<void>('DELETE', identityPath(id))
}

/** The allow-pattern grammar: a key with * standing for any run of characters. */
export const patternPattern = /^[A-Za-z0-9_*][A-Za-z0-9_.*-]*(\/[A-Za-z0-9_*][A-Za-z0-9_.*-]*)*$/
