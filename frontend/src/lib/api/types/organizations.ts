import type { RequireMfa } from './enums';
import type { GroupRef, UserRef } from './refs';
import type { Rule } from './rules';
import type { AdminUser, InviteProjectGrant, IssuedLink } from './users';

// Organizations: the short reference a project, user, identity, group, role
// or membership carries, the caller's own standing in one, and the
// organizations themselves with everything scoped to one.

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

/** The three built-in organization roles. */
export type OrgRole = 'admin' | 'member' | 'no-access';

/** Who an organization's guardrail binds. */
export type GuardrailAppliesTo = 'users' | 'identities' | 'all';

export interface OrganizationCounts {
  projects: number;
  users: number;
  identities: number;
  groups: number;
}

/** An organization, with the caller's own standing in it. */
export interface Organization extends OrganizationRef {
  description: string;
  /** Organization role slugs the caller holds; empty without a membership. */
  roles: string[];
  /** Organization-level grants in force (`project: create`, `identity: create`). */
  privileges: Rule[];
  /** Project role slugs the caller's membership applies in every project it owns. */
  projectRoles: string[];
  viaGroups: string[];
  isMember: boolean;
  counts: OrganizationCounts;
  deletedAt: string | null;
  createdBy: UserRef | null;
  createdAt: string;
  updatedAt: string;
  /** On an instance admin's `?all=true` listing only: who holds its admin role. */
  admins?: UserRef[];
}

/** `GET /organizations`: a page of them, and the licence's state for the banner. */
export interface OrganizationFilters {
  search: string;
  /** Every organization on the instance, deleted ones too (instance admins). */
  all: boolean;
}

/** Who becomes the first admin of a new organization. */
export type FirstAdmin =
  { type: 'self' } | { type: 'user'; id: string } | { type: 'email'; email: string };

export interface CreateOrganizationRequest {
  name: string;
  slug?: string;
  description?: string;
  firstAdmin?: FirstAdmin;
  /** The email case only. */
  sendMail?: boolean;
}

/** `POST /organizations`: the organization, and the emailed admin's invitation when there is one. */
export interface CreatedOrganization {
  organization: Organization;
  invite: OrganizationInvite | null;
}

export interface UpdateOrganizationRequest {
  name?: string;
  slug?: string;
  description?: string;
}

/** The caller's own rules at an organization, resolved by the server. */
export interface OrganizationPermissions {
  permissions: Rule[];
  roles: string[];
}

/** The ceilings an organization's caps sit under, in seconds. */
export interface InstanceLimits {
  sessionIdleTimeout: number;
  sessionMaxLifetime: number;
  identityTokenTtl: number;
  identityTokenTtlMin: number;
}

/** Durations are whole seconds; null means the instance's own value. */
export interface OrganizationPolicy {
  requireMfa: RequireMfa;
  sessionIdleTimeout: number | null;
  sessionMaxLifetime: number | null;
  identityTokenTtl: number | null;
  allowExternalMembers: boolean;
  /** Built-in project role slugs hidden in every project it owns. */
  hiddenRoles: string[];
  /** Memberships instance-level principals hold in it or its projects. */
  externalMemberCount: number;
  instanceLimits: InstanceLimits;
  updatedAt: string;
}

/** Any of the fields; a duration set to null goes back to the instance's value. */
export type PatchPolicyRequest = Partial<
  Pick<
    OrganizationPolicy,
    | 'requireMfa'
    | 'sessionIdleTimeout'
    | 'sessionMaxLifetime'
    | 'identityTokenTtl'
    | 'allowExternalMembers'
    | 'hiddenRoles'
  >
>;

/** A named list of forbid rules bound to everyone of one kind in the organization's projects. */
export interface Guardrail {
  id: string;
  slug: string;
  name: string;
  description: string;
  appliesTo: GuardrailAppliesTo;
  /** Project grammar; every rule is a forbid. */
  permissions: Rule[];
  createdBy: UserRef | null;
  createdAt: string;
  updatedAt: string;
}

export interface GuardrailRequest {
  slug?: string;
  name?: string;
  description?: string;
  appliesTo?: GuardrailAppliesTo;
  permissions?: Rule[];
}

/** A person as an organization's People tab lists them: owned, or an external member. */
export interface OrganizationUser extends Omit<AdminUser, 'instanceRole'> {
  instanceRole: null;
  /** The organization's own groups only. */
  groups: GroupRef[];
  canCreateIdentities: boolean;
  /** The owner; null for an external member. */
  organization: OrganizationRef | null;
  external: boolean;
}

/** What the People tab narrows by. `external` empty is both sections. */
export interface OrganizationUserFilters {
  status: AdminUser['status'] | '';
  search: string;
  external: '' | 'true' | 'false';
}

/** An invitation into an organization: its role there, its groups and its projects. */
export interface OrganizationInviteRequest {
  email: string;
  orgRole: OrgRole;
  groups: string[];
  projects: InviteProjectGrant[];
  sendMail: boolean;
}

export interface OrganizationInvite extends IssuedLink {
  user: OrganizationUser;
}
