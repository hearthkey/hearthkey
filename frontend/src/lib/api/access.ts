import { queryOptions } from '@tanstack/react-query';
import { api, post, send } from './client';
import { fetchAll, fetchPage } from './paging';
import { accessKey, accessPath } from './scope';
import type { AccessScope } from './scope';
import type {
  CreateMembershipRequest,
  CreatePrivilegeRequest,
  MemberKind,
  Membership,
  MembershipFilters,
  PageAt,
  PermissionCheck,
  PermissionCheckRequest,
  Privilege,
  PrivilegeList,
  RoleAssignment,
  RoleAssignmentRequest,
  UpdateMembershipRequest,
} from './types';

// Who reaches a project, and as what: memberships of users, identities and
// groups, the roles and additional privileges they carry, and the question
// "may this principal do this here" answered by the server. Every call takes
// an `AccessScope`: a project's slug, or an organization, whose memberships
// work the same way and also carry the project roles they apply in every
// project it owns.

const membershipsPath = (project: AccessScope) => `${accessPath(project)}/memberships`;

const membershipPath = (project: AccessScope, id: string) =>
  `${membershipsPath(project)}/${encodeURIComponent(id)}`;

const privilegesPath = (project: AccessScope, membershipId: string) =>
  `${membershipPath(project, membershipId)}/privileges`;

/**
 * Everything about one project's memberships, for invalidating after a write.
 * A group's roles reach its members' rows (`viaGroups`, the role filter), and
 * the last-admin check spans users and groups, so a write to any membership
 * invalidates every kind.
 */
export const membershipsKey = (project: AccessScope) => accessKey(project, 'memberships');

/** Every member of one kind, for leaving the ones already in out of the add dialog's picker. */
export const membershipsQueryOptions = (project: AccessScope, type: MemberKind) =>
  queryOptions({
    queryKey: accessKey(project, 'memberships', type),
    queryFn: () => fetchAll<Membership>(membershipsPath(project), 'memberships', { type }),
  });

/**
 * Every member of one kind that holds `admin`, directly or through a group:
 * all the last-admin check needs to see, however many pages the kind runs to.
 */
export const adminMembershipsQueryOptions = (project: AccessScope, type: MemberKind) =>
  queryOptions({
    queryKey: accessKey(project, 'memberships', type, 'admins'),
    queryFn: () =>
      fetchAll<Membership>(membershipsPath(project), 'memberships', { type, role: 'admin' }),
  });

/** One page of one tab of the access page. */
export const membershipPageQueryOptions = (
  project: AccessScope,
  type: MemberKind,
  params: MembershipFilters & PageAt,
) =>
  queryOptions({
    queryKey: accessKey(project, 'memberships', type, params),
    queryFn: () =>
      fetchPage<Membership>(
        membershipsPath(project),
        'memberships',
        { type, search: params.search, role: params.role },
        params,
      ),
  });

export const privilegesQueryOptions = (project: AccessScope, membershipId: string) =>
  queryOptions({
    queryKey: accessKey(project, 'memberships', membershipId, 'privileges'),
    queryFn: () =>
      api<PrivilegeList>(privilegesPath(project, membershipId)).then((r) => r.privileges),
  });

export function createMembership(project: AccessScope, input: CreateMembershipRequest) {
  return post<Membership>(membershipsPath(project), input);
}

/** Replaces the membership's whole set of role assignments. */
export function updateMembershipRoles(
  project: AccessScope,
  id: string,
  roles: RoleAssignmentRequest[],
): Promise<Membership> {
  const body: UpdateMembershipRequest = { roles };
  return send<Membership>('PATCH', membershipPath(project, id), body);
}

/** Replaces the membership's roles, its project roles (an organization's), or both. */
export function updateMembership(
  project: AccessScope,
  id: string,
  input: UpdateMembershipRequest,
): Promise<Membership> {
  return send<Membership>('PATCH', membershipPath(project, id), input);
}

export function deleteMembership(project: AccessScope, id: string) {
  return send<void>('DELETE', membershipPath(project, id));
}

export function createPrivilege(
  project: AccessScope,
  membershipId: string,
  input: CreatePrivilegeRequest,
) {
  return post<Privilege>(privilegesPath(project, membershipId), input);
}

export function deletePrivilege(project: AccessScope, membershipId: string, slug: string) {
  return send<void>(
    'DELETE',
    `${privilegesPath(project, membershipId)}/${encodeURIComponent(slug)}`,
  );
}

/** Asks the server what someone else may do here, and which rules decided it. */
export function checkPermission(project: AccessScope, query: PermissionCheckRequest) {
  return post<PermissionCheck>(`${accessPath(project)}/permissions:check`, query);
}

/**
 * The same assignment, as a write sends it back. A `PATCH` replaces the whole
 * set, so an assignment that is only meant to stay put has to be resent, and a
 * temporary one has to carry its range or it would come back permanent.
 */
export function sameAssignment(assignment: RoleAssignment): RoleAssignmentRequest {
  const input: RoleAssignmentRequest = { role: assignment.role };
  if (assignment.customRoleId) input.customRoleId = assignment.customRoleId;
  if (assignment.isTemporary && assignment.temporaryRange) {
    input.temporaryRange = assignment.temporaryRange;
  }
  return input;
}

/** How a role assignment names its role: a built-in slug, or the custom role's slug. */
export const assignmentSlug = (assignment: RoleAssignment) =>
  assignment.role === 'custom' ? (assignment.customRoleSlug ?? assignment.role) : assignment.role;
