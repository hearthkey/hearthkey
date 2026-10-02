// Organizations, as other shapes name them: the short reference a project,
// user, identity, group, role or membership carries, and the caller's own
// standing in one organization.

/** What a project, user, identity, group, role or membership carries to name its organization. */
export interface OrganizationRef {
  id: string;
  slug: string;
  name: string;
}

/** One organization membership the caller holds, directly or through groups (`/auth/me`, `/account`). */
export interface OrganizationStanding extends OrganizationRef {
  /** Organization built-in role slugs: `admin`, `member`, `no-access`. */
  roles: string[];
  /** Group slugs the standing comes through. */
  viaGroups: string[];
  /** This is the caller's owning organization. */
  owner: boolean;
  /** The organization's `project: create`, resolved. */
  canCreateProjects: boolean;
  /** The organization's `identity: create`, resolved. */
  canCreateIdentities: boolean;
}
