import { queryOptions } from '@tanstack/react-query';
import { api, base, post, send } from './client';
import { fetchAll, fetchPage } from './paging';
import type {
  AddGroupMemberRequest,
  CreateGroupRequest,
  DirectoryUserList,
  Group,
  GroupDetail,
  GroupMember,
  GroupMemberFilters,
  PageAt,
  Principal,
  UpdateGroupRequest,
} from './types';

/**
 * Groups: instance-level sets of users and identities that join projects as
 * one (D10). Managing a group is a flat instance-admin permission with no
 * finer grain, so this page hides nothing with `can()`; the route itself is
 * reached only by an instance admin (`requireInstanceAdmin`).
 */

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

export function createGroup(input: CreateGroupRequest) {
  return post<Group>(`${base}/groups`, input);
}

export function updateGroup(id: string, input: UpdateGroupRequest) {
  return send<Group>('PATCH', groupPath(id), input);
}

export function deleteGroup(id: string) {
  return send<void>('DELETE', groupPath(id));
}

export function addGroupMember(id: string, subject: Principal) {
  const body: AddGroupMemberRequest = { subject };
  return post<GroupMember>(`${groupPath(id)}/members`, body);
}

export function removeGroupMember(id: string, memberId: string) {
  return send<void>('DELETE', `${groupPath(id)}/members/${encodeURIComponent(memberId)}`);
}

/** The instance directory of users, for adding one to a group by name or email. At most 10 come back. */
export function searchDirectoryUsers(query: string) {
  const q = new URLSearchParams({ query });
  return api<DirectoryUserList>(`${base}/directory/users?${q}`).then((r) => r.users);
}
