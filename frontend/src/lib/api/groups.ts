import { queryOptions } from '@tanstack/react-query'
import { api, base, post, send, type PersonRef } from './client'

/**
 * Groups: instance-level sets of users and identities that join projects as
 * one (D10). Managing a group is a flat instance-admin permission with no
 * finer grain, so this page hides nothing with `can()`; the route itself is
 * reached only by an instance admin (`requireInstanceAdmin`).
 */

export type GroupSource = 'local' | 'oidc' | 'scim' | 'ldap'

export interface Group {
  id: string
  name: string
  slug: string
  description: string
  instanceRole: 'admin' | 'member' | null
  canCreateProjects: boolean
  source: GroupSource
  memberCount: number
  createdAt: string
  updatedAt: string
}

/**
 * One role a group holds in a project it reaches: only the fields the
 * read-only Reaches list shows, not the full membership shape a future
 * access-page task owns.
 */
export interface GroupRoleAssignment {
  id: string
  role: string
  customRoleSlug: string | null
  isTemporary: boolean
  temporaryAccessEndTime: string | null
  expired: boolean
}

export interface GroupReach {
  id: string
  slug: string
  name: string
  roles: GroupRoleAssignment[]
}

export interface GroupDetail extends Group {
  projects: GroupReach[]
}

export interface GroupMember {
  id: string
  user: PersonRef | null
  identity: { id: string; name: string } | null
  createdAt: string
}

export const groupsQueryOptions = queryOptions({
  queryKey: ['groups'],
  queryFn: () => api<{ groups: Group[] }>(`${base}/groups`).then((r) => r.groups),
})

/** Every query about one group is keyed under it, so its rows are never served to another. */
export const groupKey = (id: string, ...rest: unknown[]) => ['group', id, ...rest]

const groupPath = (id: string) => `${base}/groups/${encodeURIComponent(id)}`

export const groupQueryOptions = (id: string) =>
  queryOptions({
    queryKey: groupKey(id),
    queryFn: () => api<GroupDetail>(groupPath(id)),
  })

export const groupMembersQueryOptions = (id: string) =>
  queryOptions({
    queryKey: groupKey(id, 'members'),
    queryFn: () =>
      api<{ members: GroupMember[] }>(`${groupPath(id)}/members`).then((r) => r.members),
  })

/** The group in `groups` whose address-bar slug is `slug`, for resolving the route param to an id. */
export const groupBySlug = (groups: Group[], slug: string): Group | undefined =>
  groups.find((g) => g.slug === slug)

export function createGroup(input: { name: string; slug: string; description: string }) {
  return post<Group>(`${base}/groups`, input)
}

export function updateGroup(
  id: string,
  input: { name?: string; slug?: string; description?: string },
) {
  return send<Group>('PATCH', groupPath(id), input)
}

export function deleteGroup(id: string) {
  return send<void>('DELETE', groupPath(id))
}

export function addGroupMember(id: string, subject: { type: 'user' | 'identity'; id: string }) {
  return post<GroupMember>(`${groupPath(id)}/members`, { subject })
}

export function removeGroupMember(id: string, memberId: string) {
  return send<void>('DELETE', `${groupPath(id)}/members/${encodeURIComponent(memberId)}`)
}

/** The instance directory of users, for adding one to a group by name or email. At most 10 come back. */
export function searchDirectoryUsers(query: string) {
  const q = new URLSearchParams({ query })
  return api<{ users: (PersonRef & { email: string })[] }>(`${base}/directory/users?${q}`).then(
    (r) => r.users,
  )
}

/** A slug guessed from a name, for the New group dialog to fill in until the caller edits it. */
export function slugify(name: string): string {
  return name
    .toLowerCase()
    .normalize('NFKD')
    .replace(/[̀-ͯ]/g, '')
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^-+|-+$/g, '')
    .slice(0, 64)
}

/** The same shape a slug field must satisfy everywhere in this design (P2 §1). */
export const slugPattern = /^[a-z0-9]+(-[a-z0-9]+)*$/

export const isSlugInvalid = (slug: string): boolean =>
  slug.length === 0 || slug.length > 64 || !slugPattern.test(slug)
