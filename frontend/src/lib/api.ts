import { queryOptions } from '@tanstack/react-query'
import { m } from '@/paraglide/messages'
import { clearSession, type Session, type SessionUser } from './session'
import type { ErrorCode } from './errorCodes'

/**
 * Non-2xx response from the server, carrying its JSON error envelope when
 * present. `message` is the server's English, written for developers and logs;
 * nothing shows it to a person. `params` carries the values a translated
 * sentence needs (a limit, a rejected pattern, a retry delay).
 */
export class ApiError extends Error {
  constructor(
    public readonly status: number,
    public readonly code: string,
    message: string,
    public readonly params: Record<string, unknown> = {},
  ) {
    super(message)
    this.name = 'ApiError'
  }
}

/** One coded failure, as the server words it: the body of an error envelope, or a warning on a write. */
export interface ErrorBody {
  code: string
  message: string
  params?: Record<string, unknown>
}

interface ErrorEnvelope {
  error?: Partial<ErrorBody>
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
      envelope.error?.params ?? {},
    )
  }
  if (res.status === 204) return undefined as T
  return (await res.json()) as T
}

function send<T>(method: string, path: string, body?: unknown): Promise<T> {
  return api<T>(path, { method, body: body === undefined ? undefined : JSON.stringify(body) })
}

const post = <T>(path: string, body?: unknown) => send<T>('POST', path, body)

type Params = Record<string, unknown>

const num = (v: unknown, fallback: number) => (typeof v === 'number' ? v : fallback)
const str = (v: unknown) => (typeof v === 'string' ? v : '')

/**
 * One sentence per backend error code. `errorCodes.ts` is the list copied from
 * the backend README, and api.test.ts asserts this table covers every entry.
 */
const byCode: Record<string, (p: Params) => string> = {
  body_too_large: (p) => m.error_body_too_large({ max: num(p.max, 0) }),
  body_empty: () => m.error_body_empty(),
  body_malformed: () => m.error_body_malformed(),
  body_not_single_object: () => m.error_body_not_single_object(),
  path_invalid: () => m.error_path_invalid(),
  key_empty: () => m.error_key_empty(),
  key_too_long: (p) => m.error_key_too_long({ max: num(p.max, maxKeyLength) }),
  key_not_text: () => m.error_key_not_text(),
  key_wildcard: () => m.error_key_wildcard(),
  key_control_chars: () => m.error_key_control_chars(),
  key_shell_chars: (p) => m.error_key_shell_chars({ found: str(p.found) }),
  key_quotes: (p) => m.error_key_quotes({ found: str(p.found) }),
  key_whitespace: () => m.error_key_whitespace(),
  key_punctuation: (p) => m.error_key_punctuation({ found: str(p.found) }),
  key_colon: () => m.error_key_colon(),
  key_non_ascii: (p) => m.error_key_non_ascii({ found: str(p.found) }),
  key_structure: () => m.error_key_structure(),
  key_not_uppercase: (p) => m.error_key_not_uppercase({ found: str(p.found) }),
  key_acknowledgement_required: () => m.error_key_acknowledgement_required(),
  value_required: () => m.error_value_required(),
  value_too_large: (p) => m.error_value_too_large({ max: num(p.max, 0) }),
  value_not_utf8: () => m.error_value_not_utf8(),
  version_invalid: () => m.error_version_invalid(),
  identity_name_empty: () => m.error_identity_name_empty(),
  identity_name_too_long: (p) => m.error_identity_name_too_long({ max: num(p.max, 0) }),
  identity_name_invalid: () => m.error_identity_name_invalid(),
  first_name_empty: () => m.error_first_name_empty(),
  first_name_too_long: (p) => m.error_first_name_too_long({ max: num(p.max, 0) }),
  first_name_invalid: () => m.error_first_name_invalid(),
  last_name_empty: () => m.error_last_name_empty(),
  last_name_too_long: (p) => m.error_last_name_too_long({ max: num(p.max, 0) }),
  last_name_invalid: () => m.error_last_name_invalid(),
  pattern_invalid: (p) => m.error_pattern_invalid({ pattern: str(p.pattern) }),
  nothing_to_change: () => m.error_nothing_to_change(),
  email_invalid: () => m.error_email_invalid(),
  password_weak: (p) => m.error_password_weak({ min: num(p.min, 8), max: num(p.max, 1024) }),
  user_code_mismatch: () => m.error_user_code_mismatch(),
  unauthorized: () => m.error_unauthorized(),
  invalid_credentials: () => m.error_invalid_credentials(),
  current_password_incorrect: () => m.error_current_password_incorrect(),
  cross_site_request: () => m.error_cross_site_request(),
  user_session_required: () => m.error_user_session_required(),
  identity_cannot_write: () => m.error_identity_cannot_write(),
  secret_not_found: () => m.error_secret_not_found(),
  identity_not_found: () => m.error_identity_not_found(),
  login_request_not_found: () => m.error_login_request_not_found(),
  login_request_expired: () => m.error_login_request_expired(),
  route_not_found: () => m.error_route_not_found(),
  method_not_allowed: () => m.error_method_not_allowed(),
  versions_read_only: () => m.error_versions_read_only(),
  identity_name_taken: () => m.error_identity_name_taken(),
  setup_complete: () => m.error_setup_complete(),
  already_decided: () => m.error_already_decided(),
  rate_limited: (p) => m.error_rate_limited({ seconds: num(p.retryAfter, 60) }),
  unavailable: (p) => m.error_unavailable({ reason: str(p.reason) }),
  internal_error: () => m.error_internal_error(),
} satisfies Record<ErrorCode, (p: Params) => string>

/**
 * The one place a failure becomes words. The server's own English never
 * reaches the screen: an unknown code shows the generic sentence with the code
 * in brackets, so a half-translated screen is impossible and the gap is
 * visible to whoever reports it.
 */
export function describeError(error: unknown): string {
  if (error instanceof ApiError) return describeCode(error.code, error.params)
  if (error instanceof TypeError) return m.error_unreachable()
  return m.error_generic()
}

/** The sentence for one code and its params: an error, or a warning the server reported. */
export function describeCode(code: string, params: Params = {}): string {
  const render = byCode[code]
  return render ? render(params) : m.error_unknown_code({ code })
}

/**
 * The findings a `key_acknowledgement_required` answer asks the user to
 * acknowledge, or null for any other error. The server writes nothing until
 * the request is repeated with `acknowledgeWarnings: true`.
 */
export function flaggedWarnings(error: unknown): ErrorBody[] | null {
  if (!(error instanceof ApiError) || error.code !== 'key_acknowledgement_required') return null
  const raw = error.params.warnings
  return Array.isArray(raw)
    ? raw.filter((w): w is ErrorBody => typeof w === 'object' && w !== null && 'code' in w)
    : []
}

/** For the coverage test: the codes this table words. */
export const describedCodes = () => Object.keys(byCode)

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
export function setup(input: {
  email: string
  password: string
  firstName: string
  lastName: string
}) {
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
    queryFn: () => api<CliLogin>(`/api/v1/auth/cli/${encodeURIComponent(id)}`),
    retry: false,
  })

/**
 * Approves with the code the CLI printed. The server issues the CLI its
 * session and keeps it for the CLI to poll; nothing comes back here.
 */
export function approveCliLogin(id: string, userCode: string) {
  return post<void>(`/api/v1/auth/cli/${encodeURIComponent(id)}/approve`, { userCode })
}

export function denyCliLogin(id: string) {
  return post<void>(`/api/v1/auth/cli/${encodeURIComponent(id)}/deny`)
}

// Secrets. Values are only ever fetched one at a time, on request; the list
// never carries them.

export interface Secret {
  key: string
  comment: string
  version: number
  createdAt: string
  updatedAt: string
  /** Key checks the server applied at warn level when it accepted a write; only a PUT returns them. */
  warnings?: ErrorBody[]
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

/**
 * The list under a key prefix, filtered by the server so a prefix reaches
 * keys past the row cap. Every prefix shares the `['secrets']` key root, so
 * a mutation invalidates all of them at once.
 */
export const secretsQueryOptions = (prefix = '') =>
  queryOptions({
    queryKey: ['secrets', prefix],
    queryFn: () =>
      api<SecretList>('/api/v1/secrets' + (prefix ? `?prefix=${encodeURIComponent(prefix)}` : '')),
  })

export const secretHistoryQueryOptions = (key: string) =>
  queryOptions({
    queryKey: ['secret-history', key],
    queryFn: () => api<SecretHistory>(secretPath(key) + '/versions'),
  })

export function getSecretValue(key: string, version = 0) {
  return api<SecretValue>(secretPath(key) + (version > 0 ? `?version=${version}` : ''))
}

/**
 * Create or update. A missing comment keeps the existing one. A key the
 * server's policy flags is refused with `key_acknowledgement_required` until
 * the write is repeated with `acknowledgeWarnings`.
 */
export function putSecret(
  key: string,
  input: { value: string; comment?: string; acknowledgeWarnings?: boolean },
) {
  return send<Secret>('PUT', secretPath(key), input)
}

export function deleteSecret(key: string) {
  return send<void>('DELETE', secretPath(key))
}

/**
 * The key rules no server configuration turns off, for feedback before a
 * request: the length, and `*`, which is the allow-pattern wildcard. The rest
 * of a key's shape is the server's key policy (`HEARTHKEY_KEY_CHECK_*`), so it
 * is the server's answer, worded by `describeError`, that says what else is
 * refused.
 */
export const maxKeyLength = 256
export const keyWildcard = '*'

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
