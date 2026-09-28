import { queryOptions } from '@tanstack/react-query';
import type { Rule } from '../can';
import { api, base, post, send } from './client';
import type { PersonRef } from './client';
import { fetchAll, fetchPage } from './paging';
import type { PageAt } from './paging';
import { projectKey, projectPath } from './projects';

// Who reaches a project, and as what: memberships of users, identities and
// groups, the roles and additional privileges they carry, and the question
// "may this principal do this here" answered by the server.

/** The three kinds of principal a project membership can belong to. */
export type MemberKind = 'user' | 'identity' | 'group';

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
  hiddenBy: 'instance' | 'project' | null;
  createdAt: string;
  updatedAt: string;
}

/**
 * One role held by one membership. A temporary assignment carries the range it
 * was granted for and the window the server derived from it; `expired` is the
 * server's answer, so nothing here decides access from a clock.
 */
export interface RoleAssignment {
  id: string;
  /** A built-in slug, or `custom` with `customRoleId` and `customRoleSlug` set. */
  role: string;
  customRoleId: string | null;
  customRoleSlug: string | null;
  isTemporary: boolean;
  temporaryMode: string | null;
  temporaryRange: string | null;
  temporaryAccessStartTime: string | null;
  temporaryAccessEndTime: string | null;
  expired: boolean;
}

/** What an identity looks like to a project page: no client id, no secret. */
export interface MemberIdentity {
  id: string;
  name: string;
}

export interface MemberGroup {
  id: string;
  slug: string;
  name: string;
  memberCount: number;
}

export interface Membership {
  id: string;
  subject: { type: MemberKind; id: string };
  user: PersonRef | null;
  identity: MemberIdentity | null;
  group: MemberGroup | null;
  roles: RoleAssignment[];
  privilegeCount: number;
  /** On user and identity rows: what they also hold through groups. */
  viaGroups: { slug: string; roles: string[] }[];
  createdAt: string;
}

/** A rule list attached to one membership rather than to a role. */
export interface Privilege {
  id: string;
  slug: string;
  permissions: Rule[];
  isTemporary: boolean;
  temporaryMode: string | null;
  temporaryRange: string | null;
  temporaryAccessStartTime: string | null;
  temporaryAccessEndTime: string | null;
  expired: boolean;
}

/** What a write sends for one role assignment. */
export interface RoleAssignmentInput {
  role: string;
  customRoleId?: string;
  /** A relative range such as `4h` or `7d`; the server derives the window. */
  temporaryRange?: string;
}

/** The question the effective-access sheet asks about someone else. */
export interface PermissionQuery {
  subject: { type: MemberKind; id: string };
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

export interface PermissionAnswer {
  allowed: boolean;
  reason: 'forbidden' | 'no_rule' | 'allowed';
  matched: MatchedRule[];
}

/** A person as the directory search returns them: the one place with an email. */
export interface DirectoryUser extends PersonRef {
  email: string;
}

const membershipsPath = (project: string) => `${projectPath(project)}/memberships`;

const membershipPath = (project: string, id: string) =>
  `${membershipsPath(project)}/${encodeURIComponent(id)}`;

const privilegesPath = (project: string, membershipId: string) =>
  `${membershipPath(project, membershipId)}/privileges`;

/**
 * Everything about one project's memberships, for invalidating after a write.
 * A group's roles reach its members' rows (`viaGroups`, the role filter), and
 * the last-admin check spans users and groups, so a write to any membership
 * invalidates every kind.
 */
export const membershipsKey = (project: string) => projectKey(project, 'memberships');

/** Every member of one kind, for leaving the ones already in out of the add dialog's picker. */
export const membershipsQueryOptions = (project: string, type: MemberKind) =>
  queryOptions({
    queryKey: projectKey(project, 'memberships', type),
    queryFn: () => fetchAll<Membership>(membershipsPath(project), 'memberships', { type }),
  });

/**
 * Every member of one kind that holds `admin`, directly or through a group:
 * all the last-admin check needs to see, however many pages the kind runs to.
 */
export const adminMembershipsQueryOptions = (project: string, type: MemberKind) =>
  queryOptions({
    queryKey: projectKey(project, 'memberships', type, 'admins'),
    queryFn: () =>
      fetchAll<Membership>(membershipsPath(project), 'memberships', { type, role: 'admin' }),
  });

/** What a tab of the access page narrows its members by: a piece of the name, and a role slug. */
export interface MembershipFilters {
  search: string;
  /** Held directly or through a group; empty for every role. */
  role: string;
}

/** One page of one tab of the access page. */
export const membershipPageQueryOptions = (
  project: string,
  type: MemberKind,
  params: MembershipFilters & PageAt,
) =>
  queryOptions({
    queryKey: projectKey(project, 'memberships', type, params),
    queryFn: () =>
      fetchPage<Membership>(
        membershipsPath(project),
        'memberships',
        { type, search: params.search, role: params.role },
        params,
      ),
  });

/** Every role assignable in this project, built-ins first. */
export const projectRolesQueryOptions = (project: string) =>
  queryOptions({
    queryKey: projectKey(project, 'roles'),
    queryFn: () => fetchAll<ProjectRole>(`${projectPath(project)}/roles`, 'roles'),
  });

export const privilegesQueryOptions = (project: string, membershipId: string) =>
  queryOptions({
    queryKey: projectKey(project, 'memberships', membershipId, 'privileges'),
    queryFn: () =>
      api<{ privileges: Privilege[] }>(privilegesPath(project, membershipId)).then(
        (r) => r.privileges,
      ),
  });

/**
 * The directory search behind "Add people". It is the only call in the web UI
 * that answers with an email address, which is why it is a search rather than
 * a listing: an admin looks someone up, they do not browse everyone.
 */
export const directoryQueryOptions = (query: string) =>
  queryOptions({
    queryKey: ['directory', 'users', query],
    queryFn: () =>
      api<{ users: DirectoryUser[] }>(
        `${base}/directory/users?query=${encodeURIComponent(query)}`,
      ).then((r) => r.users),
  });

export function createMembership(
  project: string,
  input: { subject: { type: MemberKind; id: string }; roles: RoleAssignmentInput[] },
) {
  return post<Membership>(membershipsPath(project), input);
}

/** Replaces the membership's whole set of role assignments. */
export function updateMembershipRoles(
  project: string,
  id: string,
  roles: RoleAssignmentInput[],
): Promise<Membership> {
  return send<Membership>('PATCH', membershipPath(project, id), { roles });
}

export function deleteMembership(project: string, id: string) {
  return send<void>('DELETE', membershipPath(project, id));
}

export function createPrivilege(
  project: string,
  membershipId: string,
  input: { slug: string; permissions: Rule[]; temporaryRange?: string },
) {
  return post<Privilege>(privilegesPath(project, membershipId), input);
}

export function deletePrivilege(project: string, membershipId: string, slug: string) {
  return send<void>(
    'DELETE',
    `${privilegesPath(project, membershipId)}/${encodeURIComponent(slug)}`,
  );
}

/** Asks the server what someone else may do here, and which rules decided it. */
export function checkPermission(project: string, query: PermissionQuery) {
  return post<PermissionAnswer>(`${projectPath(project)}/permissions:check`, query);
}

/**
 * The same assignment, as a write sends it back. A `PATCH` replaces the whole
 * set, so an assignment that is only meant to stay put has to be resent, and a
 * temporary one has to carry its range or it would come back permanent.
 */
export function sameAssignment(assignment: RoleAssignment): RoleAssignmentInput {
  const input: RoleAssignmentInput = { role: assignment.role };
  if (assignment.customRoleId) input.customRoleId = assignment.customRoleId;
  if (assignment.isTemporary && assignment.temporaryRange) {
    input.temporaryRange = assignment.temporaryRange;
  }
  return input;
}

/** How a role assignment names its role: a built-in slug, or the custom role's slug. */
export const assignmentSlug = (assignment: RoleAssignment) =>
  assignment.role === 'custom' ? (assignment.customRoleSlug ?? assignment.role) : assignment.role;
