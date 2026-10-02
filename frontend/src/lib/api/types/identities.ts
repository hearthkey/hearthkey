// Machine identities.

import type { OrganizationRef } from './organizations';
import type { UserRef } from './refs';

export interface Identity {
  id: string;
  name: string;
  clientId: string;
  lastLoginAt: string | null;
  /** The organization that owns it; null for an instance-level one. */
  organization: OrganizationRef | null;
  /** Who made it; null when that is not known or the person is gone. */
  createdBy: UserRef | null;
  createdAt: string;
  updatedAt: string;
}

/** Returned by create and rotate: the only time the secret is readable. */
export interface IdentityCredentials extends Identity {
  clientSecret: string;
}

/** What the identities table narrows by: a piece of the name. */
export interface IdentityFilters {
  search: string;
}

export interface CreateIdentityRequest {
  name: string;
  /** The organization to own it; absent for the caller's own default (an owned user's organization, else the instance). */
  organizationId?: string | null;
}

export interface UpdateIdentityRequest {
  name?: string;
}
