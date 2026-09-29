import { queryOptions } from '@tanstack/react-query';
import { api, base, post, send } from './client';
import { fetchAll, fetchPage } from './paging';
import { projectKey, projectPath } from './projects';
import type {
  CreateMembershipRequest,
  CreatePrivilegeRequest,
  DirectoryUserList,
  MemberKind,
  Membership,
  MembershipFilters,
  PageAt,
  PermissionCheck,
  PermissionCheckRequest,
  Privilege,
  PrivilegeList,
  ProjectRole,
  RoleAssignment,
  RoleAssignmentRequest,
  UpdateMembershipRequest,
} from './types';

// Who reaches a project, and as what: memberships of users, identities and
// groups, the roles and additional privileges they carry, and the question
// "may this principal do this here" answered by the server.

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
      api<PrivilegeList>(privilegesPath(project, membershipId)).then((r) => r.privileges),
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
      api<DirectoryUserList>(`${base}/directory/users?query=${encodeURIComponent(query)}`).then(
        (r) => r.users,
      ),
  });

export function createMembership(project: string, input: CreateMembershipRequest) {
  return post<Membership>(membershipsPath(project), input);
}

/** Replaces the membership's whole set of role assignments. */
export function updateMembershipRoles(
  project: string,
  id: string,
  roles: RoleAssignmentRequest[],
): Promise<Membership> {
  const body: UpdateMembershipRequest = { roles };
  return send<Membership>('PATCH', membershipPath(project, id), body);
}

export function deleteMembership(project: string, id: string) {
  return send<void>('DELETE', membershipPath(project, id));
}

export function createPrivilege(
  project: string,
  membershipId: string,
  input: CreatePrivilegeRequest,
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
export function checkPermission(project: string, query: PermissionCheckRequest) {
  return post<PermissionCheck>(`${projectPath(project)}/permissions:check`, query);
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
