import { queryOptions } from '@tanstack/react-query'
import type { Rule } from '../can'
import { api, base, post, send, type PersonRef } from './client'
import { projectPath, type Project } from './projects'

// Instance-wide administration (P2 §6, §8): the two-step verification
// requirement, which built-in roles are hidden everywhere, who besides an
// instance admin may create a project, and the admin's view of every
// project. One area file for the whole of /admin/settings and /admin/projects
// (TF-09): they are one task and share these instance-admin-only routes.

export type RequireMfa = 'off' | 'admins' | 'everyone'

/** The three built-in roles a hide switch applies to; Admin has none. */
export type HideableRole = 'member' | 'viewer' | 'no-access'

export interface InstanceSettings {
  requireMfa: RequireMfa
  hiddenBuiltInRoles: HideableRole[]
  /** How many active users have no second factor yet, right now. */
  usersWithoutMfa: number
  /** Memberships now holding each built-in slug, for the hide confirmation. */
  hiddenRoleAssignments: Partial<Record<HideableRole, number>>
}

export const instanceSettingsQueryOptions = queryOptions({
  queryKey: ['instance-settings'],
  queryFn: () => api<InstanceSettings>(`${base}/instance/settings`),
})

/** Either field alone; the server replaces hiddenBuiltInRoles whole. */
export function updateInstanceSettings(
  input: Partial<Pick<InstanceSettings, 'requireMfa' | 'hiddenBuiltInRoles'>>,
) {
  return send<InstanceSettings>('PATCH', `${base}/instance/settings`, input)
}

/** A group, as much as the "who can create projects" picker needs of one. */
export interface GroupRef {
  id: string
  slug: string
  name: string
  memberCount: number
}

/** Who besides an instance admin may create a project (D03, D04, P2 §8). */
export interface InstancePrivilege {
  id: string
  subject: { type: 'user' | 'group'; id: string }
  user: PersonRef | null
  group: GroupRef | null
  permissions: Rule[]
  isTemporary: boolean
  temporaryAccessEndTime: string | null
  expired: boolean
  createdAt: string
}

export const instancePrivilegesQueryOptions = queryOptions({
  queryKey: ['instance-privileges'],
  queryFn: () =>
    api<{ privileges: InstancePrivilege[]; nextCursor: string | null }>(
      `${base}/instance/privileges`,
    ).then((r) => r.privileges),
})

/** The only document the server accepts today (P2 §8): create a project. */
const createProjectDocument: Rule[] = [{ subject: 'project', action: ['create'] }]

export function createInstancePrivilege(input: {
  subject: { type: 'user' | 'group'; id: string }
  temporaryRange?: string
}) {
  return post<InstancePrivilege>(`${base}/instance/privileges`, {
    ...input,
    permissions: createProjectDocument,
  })
}

export function deleteInstancePrivilege(id: string) {
  return send<void>('DELETE', `${base}/instance/privileges/${encodeURIComponent(id)}`)
}

/** At most 10 matches, per the contract; instance admin and user sessions only. */
export const directoryUsersQueryOptions = (query: string) =>
  queryOptions({
    queryKey: ['directory', 'users', query],
    queryFn: () =>
      query.trim()
        ? api<{ users: (PersonRef & { email: string })[] }>(
            `${base}/directory/users?query=${encodeURIComponent(query.trim())}`,
          ).then((r) => r.users)
        : Promise.resolve([]),
  })

/**
 * Every group, for the "Group" side of the same picker. Groups (D10) are
 * instance-scale, so the full list is fetched once and filtered in the
 * dialog; `groups.ts` (TF-08) owns the fuller shape once it exists.
 */
export const groupsQueryOptions = queryOptions({
  queryKey: ['groups', 'picker'],
  queryFn: () => api<{ groups: GroupRef[] }>(`${base}/groups`).then((r) => r.groups),
})

/**
 * The admin view of a project: everything `Project` has, plus who holds
 * `admin` here. `admins` is not yet in `P2` §1 — see this task's report.
 */
export interface AdminProject extends Project {
  admins: PersonRef[]
}

/** Every project, including deleted ones. Instance admin only (P2 §1, ?all=true). */
export const allProjectsQueryOptions = queryOptions({
  queryKey: ['projects', 'all'],
  queryFn: () =>
    api<{ projects: AdminProject[]; nextCursor: string | null }>(`${base}/projects?all=true`).then(
      (r) => r.projects,
    ),
})

export function joinProject(project: string) {
  return post<void>(`${projectPath(project)}:join`)
}

export function restoreProject(project: string, slug?: string) {
  return post<Project>(`${projectPath(project)}:restore`, slug ? { slug } : undefined)
}

/**
 * The subset of `GET /status` this page reads. Shares `status.ts`'s cache
 * entry (same key, same endpoint) rather than adding these fields to its
 * `ServerStatus`, which several other tasks also touch — see this task's report.
 */
export interface ServerFacts {
  publicUrl: string
  mailConfigured: boolean
  passkeysAvailable: boolean
}

export const serverFactsQueryOptions = queryOptions({
  queryKey: ['status'],
  queryFn: () => api<ServerFacts>(`${base}/status`),
})
