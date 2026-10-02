import type { InstanceRole, ProjectColor, SessionKind } from './enums';
import type { OrganizationRef, OrganizationStanding } from './organizations';
import type { GroupRef, TemporaryGrant } from './refs';

// The signed-in person's own page: profile, sign-in, sessions and their
// own read-only access.

/** Whether a user has an authenticator and how many passkeys, never anything about either. */
export interface MfaSummary {
  totp: boolean;
  passkeys: number;
}

/** The caller's own record, a trimmed projection of the admin `User` shape
 * (as `GET /users` returns it) to the fields this page shows. */
export interface AccountUser {
  id: string;
  email: string;
  firstName: string;
  lastName: string;
  displayName: string;
  name: string;
  photoUrl: string | null;
  /** Null for a user an organization owns. */
  instanceRole: InstanceRole | null;
  /**
   * `project: create` and `identity: create` where the person makes things by
   * default: at the instance for an instance-level person (unlike `/auth/me`'s
   * `canCreateIdentities`, which also counts every organization), in the
   * owning organization for an owned one.
   */
  canCreateProjects: boolean;
  canCreateIdentities: boolean;
  mfa: MfaSummary;
}

/** One role the caller holds in a project, with its expiry when it is temporary. */
export interface AccountRoleAssignment extends Pick<TemporaryGrant, 'temporaryAccessEndTime'> {
  role: string;
}

export interface AccountProjectAccess {
  id: string;
  slug: string;
  name: string;
  color: ProjectColor;
  /** The organization that owns the project; null for an instance-level one. */
  organization: OrganizationRef | null;
  /** Group slugs the access comes through; empty when it is direct. */
  viaGroups: string[];
  /** Inherited roles through the project's organization included. */
  roles: AccountRoleAssignment[];
}

export interface PendingEmail {
  email: string;
  expiresAt: string;
}

export interface Account {
  user: AccountUser;
  locale: string | null;
  pendingEmail: PendingEmail | null;
  passwordChangedAt: string;
  groups: GroupRef[];
  projects: AccountProjectAccess[];
  /** The organization that owns this account and manages it; null for an instance-level one. */
  organization: OrganizationRef | null;
  /** Every organization membership held, directly or through groups. */
  organizations: OrganizationStanding[];
}

/** An empty string clears `displayName` or `locale`; omitting a field leaves it as it was. */
export interface UpdateAccountRequest {
  firstName?: string;
  lastName?: string;
  displayName?: string;
  locale?: string;
}

/** What a photo upload answers: the new address, whose query string is the photo's hash. */
export interface AccountPhoto {
  photoUrl: string;
}

export interface ChangeEmailRequest {
  newEmail: string;
  currentPassword: string;
}

/** What a change of address answers: the address now waiting to be confirmed. */
export interface PendingEmailChange {
  pendingEmail: PendingEmail;
}

/** One live session, browser or CLI. */
export interface AccountSession {
  id: string;
  kind: SessionKind;
  label: string;
  userAgent: string;
  createdFrom: string;
  authMethods: string[];
  current: boolean;
  createdAt: string;
  lastUsedAt: string | null;
  expiresAt: string;
}

/** `GET /account/sessions`. */
export interface AccountSessionList {
  sessions: AccountSession[];
}

/** How many sessions `sessions:revoke-others` ended. */
export interface RevokedSessions {
  revoked: number;
}
