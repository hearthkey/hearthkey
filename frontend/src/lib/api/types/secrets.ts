import type { ErrorBody } from './errors';
import type { Principal } from './refs';

// Secrets. A secret lives in one environment of one project, in a folder of
// the project's tree; `path` is that folder and `key` is the name inside it.

/**
 * Which environment, and which folder inside it, a call is about: the address
 * a call is built from, not a body or a filter.
 */
export interface SecretsIn {
  project: string;
  env: string;
  /** Folder path, `/` for the project's root. */
  path?: string;
}

export interface Secret {
  id: string;
  key: string;
  path: string;
  comment: string;
  version: number;
  /** True when the caller may see that the key exists but not read its value. */
  secretValueHidden: boolean;
  updatedBy: Principal;
  updatedByName: string;
  createdAt: string;
  updatedAt: string;
  /** Key checks the server applied at warn level when it accepted a write; only a PUT returns them. */
  warnings?: ErrorBody[];
  /** Folders a write with `createFolders` made on the way; only a PUT returns them. */
  createdFolders?: string[];
}

export interface SecretValue extends Secret {
  /** Absent when `secretValueHidden`. */
  value?: string;
  currentVersion: number;
  createdBy: Principal;
  versionAt: string;
}

export interface SecretVersion {
  version: number;
  createdBy: Principal;
  createdByName: string;
  createdAt: string;
}

export interface SecretHistory {
  key: string;
  path: string;
  currentVersion: number;
  versions: SecretVersion[];
}

/** Create or update. A missing comment keeps the existing one. */
export interface PutSecretRequest {
  value: string;
  comment?: string;
  acknowledgeWarnings?: boolean;
  createFolders?: boolean;
  /**
   * The write means to add the key. If it is already there, the project's
   * `secretOverwrite` answers: `secret_exists`, a `secret_exists` warning to
   * acknowledge, or an ordinary update.
   */
  add?: boolean;
}

/** Keys moved from one folder of an environment to another. */
export interface MoveSecretsRequest {
  from: string;
  to: string;
  keys: string[];
}

/** How many keys a move took. */
export interface MovedSecrets {
  moved: number;
}
