import { queryOptions } from '@tanstack/react-query'
import { api, send, type ErrorBody, type Principal } from './client'
import { maxKeyLength } from './errors'
import { environmentPath, projectKey } from './projects'

// Secrets. A secret lives in one environment of one project, in a folder;
// `path` is that folder and `key` is the name inside it. Values are only ever
// fetched one at a time, on request; the list never carries them.

/** Which environment, and which folder inside it, a call is about. */
export interface SecretsIn {
  project: string
  env: string
  /** Folder path, `/` for the environment's root. */
  path?: string
}

export interface Secret {
  id: string
  key: string
  path: string
  comment: string
  version: number
  /** True when the caller may see that the key exists but not read its value. */
  secretValueHidden: boolean
  updatedBy: Principal
  updatedByName: string
  createdAt: string
  updatedAt: string
  /** Key checks the server applied at warn level when it accepted a write; only a PUT returns them. */
  warnings?: ErrorBody[]
  /** Folders a write with `createFolders` made on the way; only a PUT returns them. */
  createdFolders?: string[]
}

export interface SecretList {
  secrets: Secret[]
  nextCursor: string | null
}

export interface SecretValue extends Secret {
  /** Absent when `secretValueHidden`. */
  value?: string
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
  path: string
  currentVersion: number
  versions: SecretVersion[]
}

const rootPath = '/'

/** A folder path as a run of URL segments: each name is encoded, the slashes are not. */
const folderSegments = (path: string) =>
  path === rootPath ? '' : path.split('/').map(encodeURIComponent).join('/')

const secretsPath = ({ project, env }: SecretsIn) => `${environmentPath(project, env)}/secrets`

const secretPath = (where: SecretsIn, key: string) =>
  `${secretsPath(where)}${folderSegments(where.path ?? rootPath)}/${encodeURIComponent(key)}`

/**
 * What one folder holds, the environment's root by default. Keyed under the
 * project, so switching project never shows another project's rows and one
 * project's writes invalidate only its own.
 */
export const secretsQueryOptions = (where: SecretsIn) => {
  const path = where.path ?? rootPath
  return queryOptions({
    queryKey: projectKey(where.project, 'secrets', where.env, path),
    queryFn: () =>
      api<SecretList>(`${secretsPath(where)}?path=${encodeURIComponent(path)}&recursive=false`),
  })
}

/** Everything under one project's secrets, for invalidating after a write. */
export const secretsKey = (project: string) => projectKey(project, 'secrets')

export const secretHistoryQueryOptions = (where: SecretsIn, key: string) =>
  queryOptions({
    queryKey: projectKey(where.project, 'secret-history', where.env, where.path ?? rootPath, key),
    queryFn: () => api<SecretHistory>(secretPath(where, key) + '/versions'),
  })

export function getSecretValue(where: SecretsIn, key: string, version = 0) {
  return api<SecretValue>(secretPath(where, key) + (version > 0 ? `?version=${version}` : ''))
}

/**
 * Create or update. A missing comment keeps the existing one. A key the
 * server's policy flags is refused with `key_acknowledgement_required` until
 * the write is repeated with `acknowledgeWarnings`. A folder that does not
 * exist is `folder_not_found` unless the write asks for it with
 * `createFolders`.
 */
export function putSecret(
  where: SecretsIn,
  key: string,
  input: {
    value: string
    comment?: string
    acknowledgeWarnings?: boolean
    createFolders?: boolean
  },
) {
  return send<Secret>('PUT', secretPath(where, key), input)
}

export function deleteSecret(where: SecretsIn, key: string) {
  return send<void>('DELETE', secretPath(where, key))
}

/**
 * The key rules no server configuration turns off, for feedback before a
 * request: the length, and `*`. The rest of a key's shape is the server's key
 * policy (`HEARTHKEY_KEY_CHECK_*`), so it is the server's answer, worded by
 * `describeError`, that says what else is refused.
 */
export { maxKeyLength }
export const keyWildcard = '*'
