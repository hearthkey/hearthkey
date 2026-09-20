import { queryOptions } from '@tanstack/react-query'
import type { Rule } from '../can'
import { api, base, post, send, type PersonRef } from './client'
import { projectKey, projectPath } from './projects'

// Who reaches a project, and as what: memberships of users, identities and
// groups, the roles and additional privileges they carry, and the question
// "may this principal do this here" answered by the server.

/** The three kinds of principal a project membership can belong to. */
export type MemberKind = 'user' | 'identity' | 'group'

/** A project role: the four built-ins, then the project's own. */
export interface ProjectRole {
  /** Null on a built-in: it is a Go value, not a row. */
  id: string | null
  slug: string
  name: string
  description: string
  builtIn: boolean
  permissions: Rule[]
  assignedCount: number
  /** Built-ins only; always false on a custom role and on admin. */
  hidden: boolean
  hiddenBy: 'instance' | 'project' | null
  createdAt: string
  updatedAt: string
}

/**
 * One role held by one membership. A temporary assignment carries the range it
 * was granted for and the window the server derived from it; `expired` is the
 * server's answer, so nothing here decides access from a clock.
 */
export interface RoleAssignment {
  id: string
  /** A built-in slug, or `custom` with `customRoleId` and `customRoleSlug` set. */
  role: string
  customRoleId: string | null
  customRoleSlug: string | null
  isTemporary: boolean
  temporaryMode: string | null
  temporaryRange: string | null
  temporaryAccessStartTime: string | null
  temporaryAccessEndTime: string | null
  expired: boolean
}

/** What an identity looks like to a project page: no client id, no secret. */
export interface MemberIdentity {
  id: string
  name: string
}

export interface MemberGroup {
  id: string
  slug: string
  name: string
  memberCount: number
}

export interface Membership {
  id: string
  subject: { type: MemberKind; id: string }
  user: PersonRef | null
  identity: MemberIdentity | null
  group: MemberGroup | null
  roles: RoleAssignment[]
  privilegeCount: number
  /** On user and identity rows: what they also hold through groups. */
  viaGroups: { slug: string; roles: string[] }[]
  createdAt: string
}

/** A rule list attached to one membership rather than to a role. */
export interface Privilege {
  id: string
  slug: string
  permissions: Rule[]
  isTemporary: boolean
  temporaryMode: string | null
  temporaryRange: string | null
  temporaryAccessStartTime: string | null
  temporaryAccessEndTime: string | null
  expired: boolean
}

/** What a write sends for one role assignment. */
export interface RoleAssignmentInput {
  role: string
  customRoleId?: string
  isTemporary?: boolean
  temporaryMode?: string
  temporaryRange?: string
}

/** The question the effective-access sheet asks about someone else. */
export interface PermissionQuery {
  subject: { type: MemberKind; id: string }
  on: string
  action: string
  environment?: string
  secretPath?: string
  secretName?: string
}

/** One rule that matched the question, and where the principal holds it. */
export interface MatchedRule {
  effect: 'allow' | 'forbid'
  source: 'role' | 'privilege'
  slug: string
  /** `direct`, or `group:<slug>` when it comes through a group. */
  via: string
  ruleIndex: number
  rule: Rule
}

export interface PermissionAnswer {
  allowed: boolean
  reason: 'forbidden' | 'no_rule' | 'allowed'
  matched: MatchedRule[]
}

/** A person as the directory search returns them: the one place with an email. */
export interface DirectoryUser extends PersonRef {
  email: string
}

/** An instance group, as the group picker and the groups tab see one. */
export interface Group {
  id: string
  name: string
  slug: string
  description: string
  instanceRole: 'admin' | 'member' | null
  canCreateProjects: boolean
  source: string
  memberCount: number
  createdAt: string
  updatedAt: string
}

const membershipsPath = (project: string) => `${projectPath(project)}/memberships`

const membershipPath = (project: string, id: string) =>
  `${membershipsPath(project)}/${encodeURIComponent(id)}`

const privilegesPath = (project: string, membershipId: string) =>
  `${membershipPath(project, membershipId)}/privileges`

/** One kind of member of one project. Each tab of the access page is one of these. */
export const membershipsQueryOptions = (project: string, type: MemberKind) =>
  queryOptions({
    queryKey: projectKey(project, 'memberships', type),
    queryFn: () =>
      api<{ memberships: Membership[]; nextCursor: string | null }>(
        `${membershipsPath(project)}?type=${type}`,
      ).then((r) => r.memberships),
  })

/** Every role assignable in this project, built-ins first. */
export const projectRolesQueryOptions = (project: string) =>
  queryOptions({
    queryKey: projectKey(project, 'roles'),
    queryFn: () =>
      api<{ roles: ProjectRole[] }>(`${projectPath(project)}/roles`).then((r) => r.roles),
  })

export const privilegesQueryOptions = (project: string, membershipId: string) =>
  queryOptions({
    queryKey: projectKey(project, 'memberships', membershipId, 'privileges'),
    queryFn: () =>
      api<{ privileges: Privilege[] }>(privilegesPath(project, membershipId)).then(
        (r) => r.privileges,
      ),
  })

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
  })

/** Instance groups, for attaching one to a project. */
export const groupsQueryOptions = queryOptions({
  queryKey: ['groups'],
  queryFn: () => api<{ groups: Group[] }>(`${base}/groups`).then((r) => r.groups),
})

export function createMembership(
  project: string,
  input: { subject: { type: MemberKind; id: string }; roles: RoleAssignmentInput[] },
) {
  return post<Membership>(membershipsPath(project), input)
}

/** Replaces the membership's whole set of role assignments. */
export function updateMembershipRoles(
  project: string,
  id: string,
  roles: RoleAssignmentInput[],
): Promise<Membership> {
  return send<Membership>('PATCH', membershipPath(project, id), { roles })
}

export function deleteMembership(project: string, id: string) {
  return send<void>('DELETE', membershipPath(project, id))
}

export function createPrivilege(
  project: string,
  membershipId: string,
  input: { slug: string; permissions: Rule[]; temporaryRange?: string },
) {
  return post<Privilege>(privilegesPath(project, membershipId), input)
}

export function deletePrivilege(project: string, membershipId: string, slug: string) {
  return send<void>(
    'DELETE',
    `${privilegesPath(project, membershipId)}/${encodeURIComponent(slug)}`,
  )
}

/** Asks the server what someone else may do here, and which rules decided it. */
export function checkPermission(project: string, query: PermissionQuery) {
  return post<PermissionAnswer>(`${projectPath(project)}/permissions:check`, query)
}

/**
 * The same assignment, as a write sends it back. A `PATCH` replaces the whole
 * set, so an assignment that is only meant to stay put has to be resent, and a
 * temporary one has to carry its range or it would come back permanent.
 */
export function sameAssignment(assignment: RoleAssignment): RoleAssignmentInput {
  const input: RoleAssignmentInput = { role: assignment.role }
  if (assignment.customRoleId) input.customRoleId = assignment.customRoleId
  if (assignment.isTemporary) {
    input.isTemporary = true
    input.temporaryMode = assignment.temporaryMode ?? 'relative'
    if (assignment.temporaryRange) input.temporaryRange = assignment.temporaryRange
  }
  return input
}

/** How a role assignment names its role: a built-in slug, or the custom role's slug. */
export const assignmentSlug = (assignment: RoleAssignment) =>
  assignment.role === 'custom' ? (assignment.customRoleSlug ?? assignment.role) : assignment.role
