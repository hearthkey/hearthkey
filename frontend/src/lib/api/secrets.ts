import { queryOptions } from '@tanstack/react-query';
import { api, send } from './client';
import { maxKeyLength } from './errors';
import { listFilters, rootPath } from './folders';
import { fetchAll } from './paging';
import { environmentPath, projectKey } from './projects';
import type {
  MoveSecretsRequest,
  MovedSecrets,
  PutSecretRequest,
  Secret,
  SecretHistory,
  SecretValue,
  SecretsIn,
} from './types';

// Secrets. A secret lives in one environment of one project, in a folder of
// the project's tree; `path` is that folder and `key` is the name inside it. Values are only ever
// fetched one at a time, on request; the list never carries them.

/** A folder path as a run of URL segments: each name is encoded, the slashes are not. */
const folderSegments = (path: string) =>
  path === rootPath ? '' : path.split('/').map(encodeURIComponent).join('/');

const secretsPath = ({ project, env }: SecretsIn) => `${environmentPath(project, env)}/secrets`;

const secretPath = (where: SecretsIn, key: string) =>
  `${secretsPath(where)}${folderSegments(where.path ?? rootPath)}/${encodeURIComponent(key)}`;

/**
 * The keys one folder of one environment holds, the root by default, as the
 * side panel reads the one it opens: comment, version and whether its value is
 * hidden, never the value. Keyed under the project, so one project's writes
 * invalidate only its own. A short `staleTime` keeps a panel opened twice in a
 * row from fetching the same listing twice.
 */
export const secretsQueryOptions = (where: SecretsIn) => {
  const path = where.path ?? rootPath;
  return queryOptions({
    queryKey: projectKey(where.project, 'secrets', where.env, path),
    queryFn: () => fetchAll<Secret>(secretsPath(where), 'secrets', listFilters(path)),
    staleTime: 5_000,
  });
};

/** Everything under one project's secrets, for invalidating after a write. */
export const secretsKey = (project: string) => projectKey(project, 'secrets');

export const secretHistoryQueryOptions = (where: SecretsIn, key: string) =>
  queryOptions({
    queryKey: projectKey(where.project, 'secret-history', where.env, where.path ?? rootPath, key),
    queryFn: () => api<SecretHistory>(secretPath(where, key) + '/versions'),
  });

export function getSecretValue(where: SecretsIn, key: string, version = 0) {
  return api<SecretValue>(secretPath(where, key) + (version > 0 ? `?version=${version}` : ''));
}

/**
 * Create or update. A missing comment keeps the existing one. A key the
 * server's policy flags is refused with `key_acknowledgement_required` until
 * the write is repeated with `acknowledgeWarnings`. A folder that does not
 * exist is `folder_not_found` unless the write asks for it with
 * `createFolders`.
 */
export function putSecret(where: SecretsIn, key: string, input: PutSecretRequest) {
  return send<Secret>('PUT', secretPath(where, key), input);
}

export function deleteSecret(where: SecretsIn, key: string) {
  return send<void>('DELETE', secretPath(where, key));
}

/**
 * Moves keys from one folder of this environment to another. It never creates
 * a folder: a destination that does not exist is `folder_not_found`. The
 * server checks it as what it is, `delete` at the source and `create` at the
 * destination, since a move changes which rules cover the key.
 */
export function moveSecrets(where: SecretsIn, input: MoveSecretsRequest) {
  return send<MovedSecrets>('POST', `${secretsPath(where)}:move`, input);
}

/**
 * The key rules no server configuration turns off, for feedback before a
 * request: the length, and `*`. The rest of a key's shape is the server's key
 * policy (`HEARTHKEY_KEY_CHECK_*`), so it is the server's answer, worded by
 * `describeError`, that says what else is refused.
 */
export { maxKeyLength };
export const keyWildcard = '*';
