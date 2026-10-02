import type { MfaSummary } from './account';
import type { InstanceRole, UserStatus } from './enums';
import type { OrganizationRef } from './organizations';
import type { GroupRef, UserRef } from './refs';

// Administration: users, invitations and password resets, as only an
// instance admin sees them.

export interface AdminUser {
  id: string;
  email: string;
  firstName: string;
  lastName: string;
  displayName: string;
  /** Server-computed: what to show. Empty for an invited person who has not chosen one yet. */
  name: string;
  photoUrl: string | null;
  status: UserStatus;
  /** Null for a person an organization owns: the instance's roles are not theirs. */
  instanceRole: InstanceRole | null;
  /** The organization that owns the account; null for an instance-level one. */
  organization: OrganizationRef | null;
  /** Resolved in the owning organization for an owned person. */
  canCreateProjects: boolean;
  canCreateIdentities: boolean;
  mfa: MfaSummary;
  /** Enough of each group to name and link it. */
  groups: GroupRef[];
  inviteExpiresAt: string | null;
  lastLoginAt: string | null;
  createdAt: string;
  updatedAt: string;
}

/** What the users table narrows by: a status (empty for every one) and a piece of the name or email. */
export interface UserFilters {
  status: UserStatus | '';
  search: string;
}

export interface InviteProjectGrant {
  project: string;
  roles: string[];
}

export interface InviteRequest {
  email: string;
  instanceRole: InstanceRole;
  groups: string[];
  projects: InviteProjectGrant[];
  sendMail: boolean;
}

/**
 * What an invitation, a resend or a password reset answers. The link is
 * shown once: nothing here is ever written into a query's cache, only into a
 * mutation's own (uncached) result.
 */
export interface IssuedLink {
  link: string;
  linkExpiresAt: string;
  mailSent: boolean;
}

/** What an invitation answers: the person as they now stand, and their link. */
export interface IssuedInvite extends IssuedLink {
  user: AdminUser;
}

/** `GET /directory/users`: at most ten people, by name or email. */
export interface DirectoryUserList {
  users: UserRef[];
}
