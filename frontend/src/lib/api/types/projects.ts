import type { ProjectColor, SecretOverwrite } from './enums';
import type { OrganizationRef } from './organizations';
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
  /** The organization that owns it; null for an instance-level project. */
  organization: OrganizationRef | null;
  /**
   * The level whose two-step verification requirement applies to the caller
   * here: the project's organization, else the instance, else none.
   */
  mfaRequiredBy: 'instance' | 'organization' | null;
  /** This session may not open it: its organization requires a second step of the caller and the sign-in took none. */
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
  /** The owning organization's id; absent for the caller's own default, null for instance-level. */
  organizationId?: string | null;
}

export interface UpdateProjectRequest {
  name?: string;
  slug?: string;
  description?: string;
  color?: ProjectColor;
  /**
   * Moves the project into an organization, or out of one with null. A
   * project in one organization goes to another in two steps, out and then
   * in; naming another while it has one is refused.
   */
  organizationId?: string | null;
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
