import type {
  AdminUser,
  GroupRef,
  InviteProjectGrant,
  IssuedLink,
  Membership,
  OrganizationRef,
  Privilege,
  RequireMfa,
  Role,
  RoleAssignment,
  RoleAssignmentRequest,
  Rule,
  UserRef,
} from '@/lib/api';

// The shapes the enterprise routes send and take: the licence, the
// organizations and everything scoped to one. The open shapes they extend
// come from `@/lib/api`; nothing there names these.

/** Where the instance's licence stands. Only `licensed` and `grace` turn features on. */
export type LicenseState = 'community' | 'licensed' | 'grace' | 'lapsed';

/** What the last check-in with the licence service came to. */
export type CheckInOutcome =
  'ok' | 'revoked' | 'bound_elsewhere' | 'invalid' | 'unreachable' | 'lease_refused';

/** The three counts a check-in sends, exactly as sent. */
export interface CheckInCounts {
  organizations: number;
  activePeople: number;
  identities: number;
}

export interface LastCheckIn {
  at: string;
  outcome: CheckInOutcome;
  counts: CheckInCounts;
}

/** `GET /instance/license`. The key itself is never sent back. */
export interface License {
  state: LicenseState;
  /** Licensed or in grace: the same as `/status`. */
  licensed: boolean;
  features: { organizations: boolean };
  /** `HEARTHKEY_LICENSE_KEY` is set: the page cannot change or remove the key. */
  keyFromEnvironment: boolean;
  licenseId: string | null;
  subscriptionEndsAt: string | null;
  leaseIssuedAt: string | null;
  leaseValidUntil: string | null;
  /** When the licence service revoked the key; grace starts then. */
  revokedAt: string | null;
  /** Set in grace, and once lapsed (when the grace ended). */
  graceEndsAt: string | null;
  lastCheckIn: LastCheckIn | null;
}

export interface LicenseKeyRequest {
  key: string;
}

/**
 * The licence as an organization admin may see it, on `GET /organizations`:
 * enough for the banner, nothing about the key. `lapsesAt` is set in grace.
 */
export interface LicenseBanner {
  state: LicenseState;
  lapsesAt: string | null;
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

/**
 * A membership as the organization's routes answer it: the project
 * membership's fields, plus where it attaches, whether its holder comes from
 * outside, and the project roles it applies in every owned project.
 */
export interface OrganizationMembership extends Membership {
  scope: 'project' | 'organization';
  organization: OrganizationRef | null;
  inherited: boolean;
  external: boolean;
  projectRoles: RoleAssignment[];
}

/** An organization membership's write: its own roles, its project roles, or both. */
export interface PatchOrganizationMembershipRequest {
  roles?: RoleAssignmentRequest[];
  projectRoles?: RoleAssignmentRequest[];
}

/**
 * A privilege on an organization membership: `scope` grants at the
 * organization (`project: create`, `identity: create`), `projects` a document
 * that applies in every project it owns.
 */
export interface OrganizationPrivilege extends Privilege {
  target: 'scope' | 'projects';
}

export interface CreateOrganizationPrivilegeRequest {
  slug: string;
  permissions: Rule[];
  target: 'scope' | 'projects';
  temporaryRange?: string;
}

/** A role on an organization's list: a built-in organization role, or a custom project role. */
export interface OrganizationRole extends Role {
  scope: 'project' | 'organization';
  organization: OrganizationRef | null;
}
