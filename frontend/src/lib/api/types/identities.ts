// Machine identities.

export interface Identity {
  id: string;
  name: string;
  clientId: string;
  lastLoginAt: string | null;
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
