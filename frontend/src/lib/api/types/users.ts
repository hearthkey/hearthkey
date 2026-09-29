import type { MfaSummary } from './account';
import type { InstanceRole, RequireMfa, UserStatus } from './enums';
import type { GroupRef, PersonRef } from './refs';

// Administration: users, invitations and password resets (D04), as only an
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
  instanceRole: InstanceRole;
  canCreateProjects: boolean;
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
  users: PersonRef[];
}

/**
 * The two-step policy and which built-in project roles are hidden everywhere
 * (D06 enforcement; D15's roles page), as the users page reads them.
 */
export interface InstancePolicy {
  requireMfa: RequireMfa;
  hiddenBuiltInRoles: string[];
}
