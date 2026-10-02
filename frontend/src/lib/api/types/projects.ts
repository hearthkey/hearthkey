import type { ProjectColor, SecretOverwrite } from './enums';
import type { Rule } from './rules';

// Projects and environments.

export interface Environment {
  id: string;
  name: string;
  slug: string;
  position: number;
  createdAt: string;
  updatedAt: string;
}

export interface Project {
  id: string;
  name: string;
  slug: string;
  description: string;
  color: ProjectColor;
  /** Absent from a server that does not serve it; the settings page hides the toggle then. */
  enforceMfa?: boolean;
  /** This session may not open it: it enforces two-step verification and the sign-in took none. */
  mfaRequired: boolean;
  /** What adding a key that is already there does. */
  secretOverwrite: SecretOverwrite;
  /** The slugs a new secret starts in, in position order; empty leaves it to the page. */
  defaultEnvironments: string[];
  /** In position order. */
  environments: Environment[];
  /** The caller's role slugs here; custom roles by slug. */
  roles: string[];
  /** Group slugs the access comes through; empty when it is direct. */
  viaGroups: string[];
  isMember: boolean;
  deletedAt: string | null;
  createdAt: string;
  updatedAt: string;
}

/** The caller's own rules in one project, already resolved by the server. */
export interface ProjectPermissions {
  permissions: Rule[];
  roles: string[];
}

export interface CreateEnvironmentRequest {
  name: string;
  slug: string;
}

export interface CreateProjectRequest {
  name: string;
  /** Derived from the name on the server when left out. */
  slug?: string;
  description?: string;
  /** One of the ten at random on the server when left out. */
  color?: ProjectColor;
  /** Either this, a starting list, or neither for the server's own default. */
  environments?: CreateEnvironmentRequest[];
  /** An existing project's environment names instead of a list. */
  environmentsFrom?: string;
}

export interface UpdateProjectRequest {
  name?: string;
  slug?: string;
  description?: string;
  color?: ProjectColor;
  enforceMfa?: boolean;
  secretOverwrite?: SecretOverwrite;
  /** The whole set; `[]` clears it. */
  defaultEnvironments?: string[];
}

export interface UpdateEnvironmentRequest {
  name?: string;
  slug?: string;
  position?: number;
  /** With a slug change: rewrite roles and privileges that name the old one. */
  rewriteRules?: boolean;
}
