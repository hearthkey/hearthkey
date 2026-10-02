import type { MembershipScope } from './enums';
import type { OrganizationRef } from './organizations';
import type { GroupSubject, IdentityRef, UserRef, Subject, TemporaryGrant } from './refs';
import type { Rule } from './rules';

// Who reaches a project, and as what: memberships of users, identities and
// groups, the roles and additional privileges they carry, and the question
// "may this principal do this here" answered by the server.

/** One role held by one membership, with the temporary fields every grant carries. */
export interface RoleAssignment extends TemporaryGrant {
  id: string;
  /** A built-in slug, or `custom` with `customRoleId` and `customRoleSlug` set. */
  role: string;
  customRoleId: string | null;
  customRoleSlug: string | null;
}

/** A group a principal's access also comes through, and the roles it carries. */
export interface ViaGroup {
  slug: string;
  roles: string[];
  /** Set when the group's access comes through its membership of the project's organization. */
  organization: OrganizationRef | null;
}

export interface Membership {
  id: string;
  subject: Subject;
  user: UserRef | null;
  identity: IdentityRef | null;
  group: GroupSubject | null;
  roles: RoleAssignment[];
  privilegeCount: number;
  /** On user and identity rows: what they also hold through groups. */
  viaGroups: ViaGroup[];
  /** `organization` on a row that attaches to the project's organization rather than the project. */
  scope: MembershipScope;
  /** Set when `scope` is `organization`. */
  organization: OrganizationRef | null;
  /**
   * A row the project's organization grants: its id is the organization
   * membership's, `roles` are that membership's project roles, and the
   * project's own routes refuse to change it (`membership_inherited`).
   */
  inherited: boolean;
  /** The principal is instance-level and this membership is in an organization or one of its projects. */
  external: boolean;
  /** On an organization membership: the project roles it applies in every project the organization owns. */
  projectRoles: RoleAssignment[];
  createdAt: string;
}

/** A rule list attached to one membership rather than to a role. */
export interface Privilege extends TemporaryGrant {
  id: string;
  slug: string;
  permissions: Rule[];
  /** `scope` on every project membership's privilege; `projects` reaches every project an organization owns. */
  target: 'scope' | 'projects';
}

/** `GET …/memberships/{id}/privileges`. */
export interface PrivilegeList {
  privileges: Privilege[];
}

/** What a write sends for one role assignment. */
export interface RoleAssignmentRequest {
  role: string;
  customRoleId?: string;
  /** A relative range such as `4h` or `7d`; the server derives the window. */
  temporaryRange?: string;
}

export interface CreateMembershipRequest {
  subject: Subject;
  roles: RoleAssignmentRequest[];
  /** An organization membership only: the project roles it applies in every project it owns. */
  projectRoles?: RoleAssignmentRequest[];
}

/**
 * Replaces the membership's whole set of role assignments, its project roles
 * (an organization membership only), or both: each set given is replaced
 * whole, and one left out stays as it is.
 */
export interface UpdateMembershipRequest {
  roles?: RoleAssignmentRequest[];
  projectRoles?: RoleAssignmentRequest[];
}

export interface CreatePrivilegeRequest {
  slug: string;
  permissions: Rule[];
  temporaryRange?: string;
  /**
   * An organization membership only: `scope` grants at the organization
   * (`project: create`, `identity: create`), `projects` a document that applies
   * in every project it owns. Absent is `scope`.
   */
  target?: 'scope' | 'projects';
}

/** The question the effective-access sheet asks about someone else. */
export interface PermissionCheckRequest {
  subject: Subject;
  on: string;
  action: string;
  environment?: string;
  secretPath?: string;
  secretName?: string;
}

/** One rule that matched the question, and where the principal holds it. */
export interface MatchedRule {
  effect: 'allow' | 'forbid';
  /** A guardrail is a forbid-only rule list the project's organization binds to everyone in its projects. */
  source: 'role' | 'privilege' | 'guardrail';
  /** The role, privilege or guardrail slug. */
  slug: string;
  /**
   * `direct`, `group:<slug>`, `organization:<slug>`, `organization:<slug>
   * group:<slug>`, or for a guardrail `guardrail:<organization>/<slug>`.
   */
  via: string;
  ruleIndex: number;
  rule: Rule;
}

/** The server's answer to a `PermissionCheckRequest`, with the rules that decided it. */
export interface PermissionCheck {
  allowed: boolean;
  reason: 'forbidden' | 'no_rule' | 'allowed';
  matched: MatchedRule[];
}

/** What a tab of the access page narrows its members by: a piece of the name, and a role slug. */
export interface MembershipFilters {
  search: string;
  /** Held directly or through a group; empty for every role. */
  role: string;
}
