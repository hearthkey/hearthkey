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
}

export interface UpdateIdentityRequest {
  name?: string;
}
