import { queryOptions } from '@tanstack/react-query'
import { api, base, send, type ErrorBody, type Principal } from './client'
import { maxKeyLength } from './errors'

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
const secretPath = (key: string) => `${base}/secrets/${encodeURIComponent(key)}`

/**
 * The list under a key prefix, filtered by the server so a prefix reaches
 * keys past the row cap. Every prefix shares the `['secrets']` key root, so
 * a mutation invalidates all of them at once.
 */
export const secretsQueryOptions = (prefix = '') =>
  queryOptions({
    queryKey: ['secrets', prefix],
    queryFn: () =>
      api<SecretList>(`${base}/secrets` + (prefix ? `?prefix=${encodeURIComponent(prefix)}` : '')),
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
export { maxKeyLength }
export const keyWildcard = '*'
