import type { HiddenBy } from './enums';
import type { GroupSubject, IdentityRef, PersonRef, Subject, TemporaryGrant } from './refs';
import type { Rule } from './rules';

// Who reaches a project, and as what: memberships of users, identities and
// groups, the roles and additional privileges they carry, and the question
// "may this principal do this here" answered by the server.

/** A project role: the four built-ins, then the project's own. */
export interface ProjectRole {
  /** Null on a built-in: it is a Go value, not a row. */
  id: string | null;
  slug: string;
  name: string;
  description: string;
  builtIn: boolean;
  permissions: Rule[];
  assignedCount: number;
  /** Built-ins only; always false on a custom role and on admin. */
  hidden: boolean;
  hiddenBy: HiddenBy | null;
  createdAt: string;
  updatedAt: string;
}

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
}

export interface Membership {
  id: string;
  subject: Subject;
  user: PersonRef | null;
  identity: IdentityRef | null;
  group: GroupSubject | null;
  roles: RoleAssignment[];
  privilegeCount: number;
  /** On user and identity rows: what they also hold through groups. */
  viaGroups: ViaGroup[];
  createdAt: string;
}

/** A rule list attached to one membership rather than to a role. */
export interface Privilege extends TemporaryGrant {
  id: string;
  slug: string;
  permissions: Rule[];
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
}

/** Replaces the membership's whole set of role assignments. */
export interface UpdateMembershipRequest {
  roles: RoleAssignmentRequest[];
}

export interface CreatePrivilegeRequest {
  slug: string;
  permissions: Rule[];
  temporaryRange?: string;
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
  source: 'role' | 'privilege';
  slug: string;
  /** `direct`, or `group:<slug>` when it comes through a group. */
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
