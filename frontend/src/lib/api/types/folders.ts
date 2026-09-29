// Folders: one tree per project, shared by every environment.

/**
 * Which project, and which folder of its tree, a folder call is about: the
 * address a call is built from, not a body or a filter.
 */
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

/** A folder made inside the one at `path`. Missing levels above it are made with it. */
export interface CreateFolderRequest {
  path: string;
  name: string;
  description?: string;
}

/** A rename, a move to another parent, or both. */
export interface UpdateFolderRequest {
  name?: string;
  description?: string;
  parentPath?: string;
}
