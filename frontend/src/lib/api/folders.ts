import { queryOptions } from '@tanstack/react-query';
import { api, send } from './client';
import { projectKey, projectPath } from './projects';

// Folders. A folder is a row with a parent and its absolute path stored on it.
// The tree is the project's, one tree that every environment shares; a secret
// lives in one environment and one folder, and its key is the last segment
// only. Every project has a root folder, so a secret always has a location.

/** Which project, and which folder of its tree, a folder call is about. */
export interface FoldersIn {
  project: string;
  /** Folder path, `/` for the project's root. */
  path?: string;
}

export interface Folder {
  id: string;
  /** One segment: no `/`, no `*`. Empty only for the root. */
  name: string;
  /** The absolute path, `/`, `/jellyfin` or `/jellyfin/db`. */
  path: string;
  parentId: string | null;
  projectId: string;
  description: string;
  /**
   * What the folder holds directly: the secrets the caller may describe,
   * across every environment, and its subfolders.
   */
  secretCount: number;
  folderCount: number;
  createdAt: string;
  updatedAt: string;
}

export interface FolderList {
  folders: Folder[];
  nextCursor: string | null;
}

/** Every project's first folder. */
export const rootPath = '/';

/** The absolute path of a folder named `name` inside `parent`. */
export const childPath = (parent: string, name: string) =>
  parent === rootPath ? `/${name}` : `${parent}/${name}`;

/** The folder one level up; the root is its own parent. */
export const parentPath = (path: string) => {
  const cut = path.lastIndexOf('/');
  return cut <= 0 ? rootPath : path.slice(0, cut);
};

/** The names on the way to a path, the root excluded: `/a/b` → `["a", "b"]`. */
export const pathSegments = (path: string) =>
  path === rootPath ? [] : path.replace(/^\//, '').split('/');

/** The `$` splat that addresses a folder: empty at the root, no leading slash. */
export const pathSplat = (path: string) => (path === rootPath ? '' : path.slice(1));

/** The folder a `$` splat names: `` → `/`, `jellyfin/db` → `/jellyfin/db`. */
export function splatPath(splat: string | undefined) {
  const trimmed = (splat ?? '').replace(/^\/+|\/+$/g, '');
  return trimmed === '' ? rootPath : '/' + trimmed;
}

/** Whether a typed destination can be a folder at all, before it is sent. */
export const isFolderPath = (path: string) =>
  path === rootPath ||
  (path.startsWith('/') && !path.includes('*') && !path.includes('//') && !path.endsWith('/'));

const foldersPath = ({ project }: FoldersIn) => `${projectPath(project)}/folders`;

/** `path`, `recursive` and the filter box's `search`, as the list routes take them. */
export function listQuery(path: string, search = '') {
  const q = new URLSearchParams({ path, recursive: 'false' });
  if (search !== '') q.set('search', search);
  return q.toString();
}

/**
 * The folders directly inside one folder, the project's root by default.
 * Keyed under the project, like every other project query, and under the
 * filter, so the filtered answer is its own entry and the unfiltered one stays
 * on screen while it loads.
 */
export const foldersQueryOptions = (where: FoldersIn, options: { search?: string } = {}) => {
  const path = where.path ?? rootPath;
  const search = options.search ?? '';
  return queryOptions({
    queryKey: projectKey(where.project, 'folders', path, search),
    queryFn: () => api<FolderList>(`${foldersPath(where)}?${listQuery(path, search)}`),
  });
};

/** Everything under one project's folders, for invalidating after a write. */
export const foldersKey = (project: string) => projectKey(project, 'folders');

/** Creates a folder inside the folder `where` names. Missing levels above it are created with it. */
export function createFolder(where: FoldersIn, input: { name: string; description?: string }) {
  return send<Folder>('POST', foldersPath(where), { path: where.path ?? rootPath, ...input });
}

/**
 * Renames a folder, moves it, or both. Moving changes which rules apply to
 * everything underneath, so the server checks the subtree as well as the
 * folder. Every environment's secrets in it go with it.
 */
export function updateFolder(
  where: FoldersIn,
  id: string,
  input: { name?: string; description?: string; parentPath?: string },
) {
  return send<Folder>('PATCH', `${foldersPath(where)}/${encodeURIComponent(id)}`, input);
}

/**
 * Deletes a folder. One that holds anything, in any environment, needs
 * `recursive`, else `folder_not_empty`; `recursive` takes every environment's
 * secrets in the subtree with it.
 */
export function deleteFolder(where: FoldersIn, id: string, recursive = false) {
  const path = `${foldersPath(where)}/${encodeURIComponent(id)}`;
  return send<void>('DELETE', recursive ? `${path}?recursive=true` : path);
}
