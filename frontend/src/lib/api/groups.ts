import { queryOptions } from '@tanstack/react-query';
import { api, post, send } from './client';
import { fetchAll, fetchPage } from './paging';
import { adminKey, adminPath } from './scope';
import type { OrganizationScope } from './scope';
import type {
  AddGroupMemberRequest,
  CreateGroupRequest,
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
 * one. Managing a group is a flat instance-admin permission with no
 * finer grain, so this page hides nothing with `can()`; the route itself is
 * reached only by an instance admin (`requireInstanceAdmin`). With a
 * `scope`, the same calls go to one organization's own groups, keyed under it.
 */

/** Every group in a scope: the list beside a group's page, and the pickers that offer one. */
export const groupListQueryOptions = (scope?: OrganizationScope) =>
  queryOptions({
    queryKey: adminKey(scope, 'groups'),
    queryFn: () => fetchAll<Group>(`${adminPath(scope)}/groups`, 'groups'),
  });

/** Every group of the instance. */
export const groupsQueryOptions = groupListQueryOptions();

/** Every query about one group is keyed under it, so its rows are never served to another. */
export const groupKey = (id: string, ...rest: unknown[]) => ['group', id, ...rest];

/** `groupKey`, under the scope the group belongs to. */
const scopedGroupKey = (scope: OrganizationScope | undefined, id: string, ...rest: unknown[]) =>
  adminKey(scope, ...groupKey(id, ...rest));

const groupPath = (id: string, scope?: OrganizationScope) =>
  `${adminPath(scope)}/groups/${encodeURIComponent(id)}`;

export const groupQueryOptions = (id: string, scope?: OrganizationScope) =>
  queryOptions({
    queryKey: scopedGroupKey(scope, id),
    queryFn: () => api<GroupDetail>(groupPath(id, scope)),
  });

/** Every member of one group, for leaving the ones already in it out of the add dialog. */
export const groupMembersQueryOptions = (id: string, scope?: OrganizationScope) =>
  queryOptions({
    queryKey: scopedGroupKey(scope, id, 'members'),
    queryFn: () => fetchAll<GroupMember>(`${groupPath(id, scope)}/members`, 'members'),
  });

/** One page of a group's members table. */
export const groupMemberPageQueryOptions = (
  id: string,
  params: GroupMemberFilters & PageAt,
  scope?: OrganizationScope,
) =>
  queryOptions({
    queryKey: scopedGroupKey(scope, id, 'members', params),
    queryFn: () =>
      fetchPage<GroupMember>(
        `${groupPath(id, scope)}/members`,
        'members',
        { search: params.search },
        params,
      ),
  });

/** Everything about one group in its scope, for invalidating after a write. */
export const scopedGroupQueryKey = (id: string, scope?: OrganizationScope) =>
  scopedGroupKey(scope, id);

/** The group in `groups` whose address-bar slug is `slug`, for resolving the route param to an id. */
export const groupBySlug = (groups: Group[], slug: string): Group | undefined =>
  groups.find((g) => g.slug === slug);

export function createGroup(input: CreateGroupRequest, scope?: OrganizationScope) {
  return post<Group>(`${adminPath(scope)}/groups`, input);
}

export function updateGroup(id: string, input: UpdateGroupRequest, scope?: OrganizationScope) {
  return send<Group>('PATCH', groupPath(id, scope), input);
}

export function deleteGroup(id: string, scope?: OrganizationScope) {
  return send<void>('DELETE', groupPath(id, scope));
}

export function addGroupMember(id: string, subject: Principal, scope?: OrganizationScope) {
  const body: AddGroupMemberRequest = { subject };
  return post<GroupMember>(`${groupPath(id, scope)}/members`, body);
}

export function removeGroupMember(id: string, memberId: string, scope?: OrganizationScope) {
  return send<void>('DELETE', `${groupPath(id, scope)}/members/${encodeURIComponent(memberId)}`);
}
