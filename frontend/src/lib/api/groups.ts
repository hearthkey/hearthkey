import { queryOptions } from '@tanstack/react-query';
import type { RoleAssignment } from './access';
import { api, base, post, send } from './client';
import type { PersonRef } from './client';
import { fetchAll, fetchPage } from './paging';
import type { PageAt } from './paging';

/**
 * Groups: instance-level sets of users and identities that join projects as
 * one (D10). Managing a group is a flat instance-admin permission with no
 * finer grain, so this page hides nothing with `can()`; the route itself is
 * reached only by an instance admin (`requireInstanceAdmin`).
 */

export type GroupSource = 'local' | 'oidc' | 'scim' | 'ldap';

export interface Group {
  id: string;
  name: string;
  slug: string;
  description: string;
  instanceRole: 'admin' | 'member' | null;
  canCreateProjects: boolean;
  source: GroupSource;
  memberCount: number;
  createdAt: string;
  updatedAt: string;
}

export interface GroupReach {
  id: string;
  slug: string;
  name: string;
  /** The full role-assignment shape the access page reads, so its own RoleChips can draw these too. */
  roles: RoleAssignment[];
}

export interface GroupDetail extends Group {
  projects: GroupReach[];
}

export interface GroupMember {
  id: string;
  user: PersonRef | null;
  identity: { id: string; name: string } | null;
  createdAt: string;
}

/** Every group: the list beside a group's page, and the pickers that offer one. */
export const groupsQueryOptions = queryOptions({
  queryKey: ['groups'],
  queryFn: () => fetchAll<Group>(`${base}/groups`, 'groups'),
});

/** Every query about one group is keyed under it, so its rows are never served to another. */
export const groupKey = (id: string, ...rest: unknown[]) => ['group', id, ...rest];

const groupPath = (id: string) => `${base}/groups/${encodeURIComponent(id)}`;

export const groupQueryOptions = (id: string) =>
  queryOptions({
    queryKey: groupKey(id),
    queryFn: () => api<GroupDetail>(groupPath(id)),
  });

/** Every member of one group, for leaving the ones already in it out of the add dialog. */
export const groupMembersQueryOptions = (id: string) =>
  queryOptions({
    queryKey: groupKey(id, 'members'),
    queryFn: () => fetchAll<GroupMember>(`${groupPath(id)}/members`, 'members'),
  });

/** What a group's members table narrows by: a piece of a member's name. */
export interface GroupMemberFilters {
  search: string;
}

/** One page of a group's members table. */
export const groupMemberPageQueryOptions = (id: string, params: GroupMemberFilters & PageAt) =>
  queryOptions({
    queryKey: groupKey(id, 'members', params),
    queryFn: () =>
      fetchPage<GroupMember>(
        `${groupPath(id)}/members`,
        'members',
        { search: params.search },
        params,
      ),
  });

/** The group in `groups` whose address-bar slug is `slug`, for resolving the route param to an id. */
export const groupBySlug = (groups: Group[], slug: string): Group | undefined =>
  groups.find((g) => g.slug === slug);

export function createGroup(input: { name: string; slug: string; description: string }) {
  return post<Group>(`${base}/groups`, input);
}

export function updateGroup(
  id: string,
  input: { name?: string; slug?: string; description?: string },
) {
  return send<Group>('PATCH', groupPath(id), input);
}

export function deleteGroup(id: string) {
  return send<void>('DELETE', groupPath(id));
}

export function addGroupMember(id: string, subject: { type: 'user' | 'identity'; id: string }) {
  return post<GroupMember>(`${groupPath(id)}/members`, { subject });
}

export function removeGroupMember(id: string, memberId: string) {
  return send<void>('DELETE', `${groupPath(id)}/members/${encodeURIComponent(memberId)}`);
}

/** The instance directory of users, for adding one to a group by name or email. At most 10 come back. */
export function searchDirectoryUsers(query: string) {
  const q = new URLSearchParams({ query });
  return api<{ users: (PersonRef & { email: string })[] }>(`${base}/directory/users?${q}`).then(
    (r) => r.users,
  );
}
