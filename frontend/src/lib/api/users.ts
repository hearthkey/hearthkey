import { queryOptions } from '@tanstack/react-query';
import { api, base, post, send } from './client';
import { fetchPage } from './paging';
import { adminKey, adminPath } from './scope';
import type { OrganizationScope } from './scope';
import type {
  AdminUser,
  DirectoryUserList,
  InstanceSettings,
  InstanceRole,
  InviteRequest,
  IssuedInvite,
  IssuedLink,
  PageAt,
  UserFilters,
  UserStatus,
} from './types';

/**
 * Administration: users, invitations and password resets. Every route
 * here needs the instance `member` permission, which only an instance admin
 * holds; the route guard keeps this app from ever calling it as anyone else.
 * With a `scope`, the same calls go to one organization's people (its own,
 * and the members it has from outside), keyed under it.
 */

const usersPath = (id: string, scope?: OrganizationScope) =>
  `${adminPath(scope)}/users/${encodeURIComponent(id)}`;

/** Everything about one scope's people, for invalidating after a write. */
export const usersKey = (scope?: OrganizationScope) => adminKey(scope, 'users');

/** One page of the users table. The server filters, so a match on a later page is never missed. */
export const userPageQueryOptions = (params: UserFilters & PageAt, scope?: OrganizationScope) =>
  queryOptions({
    queryKey: [...usersKey(scope), params],
    queryFn: () =>
      fetchPage<AdminUser>(
        `${adminPath(scope)}/users`,
        'users',
        { status: params.status, search: params.search },
        params,
      ),
  });

/**
 * How many users hold a status (every user when empty): one row asked for,
 * and the count read from `totalCount`, so nothing counts a whole list.
 */
export const userCountQueryOptions = (status: UserStatus | '' = '', scope?: OrganizationScope) =>
  queryOptions({
    queryKey: [...usersKey(scope), 'count', status],
    queryFn: () =>
      fetchPage<AdminUser>(
        `${adminPath(scope)}/users`,
        'users',
        { status },
        { limit: 1, cursor: null },
      ).then((r) => r.totalCount),
  });

export function inviteUser(input: InviteRequest) {
  return post<IssuedInvite>(`${base}/users`, input);
}

export function resendInvite(id: string, sendMail: boolean, scope?: OrganizationScope) {
  return post<IssuedLink>(`${usersPath(id, scope)}:resend-invite`, { sendMail });
}

export function sendPasswordReset(id: string, sendMail: boolean, scope?: OrganizationScope) {
  return post<IssuedLink>(`${usersPath(id, scope)}:reset-password`, { sendMail });
}

export function updateUserInstanceRole(id: string, instanceRole: InstanceRole) {
  return send<AdminUser>('PATCH', usersPath(id), { instanceRole });
}

export function setUserStatus(
  id: string,
  status: Exclude<UserStatus, 'invited'>,
  scope?: OrganizationScope,
) {
  return send<AdminUser>('PATCH', usersPath(id, scope), { status });
}

/** Anonymises the account; the row stays because history still refers to it. */
export function deleteUser(id: string, email: string, scope?: OrganizationScope) {
  return send<void>('DELETE', `${usersPath(id, scope)}?confirm=${encodeURIComponent(email)}`);
}

export function removeUserPhoto(id: string) {
  return send<void>('DELETE', `${usersPath(id)}/photo`);
}

/** Removes every factor and recovery code and revokes their sessions. */
export function resetUserMfa(id: string, scope?: OrganizationScope) {
  return post<void>(`${usersPath(id, scope)}:reset-mfa`);
}

/**
 * The directory search: at most ten people by name or email, the only call in
 * the web UI that answers with an email address, which is why it is a search
 * rather than a listing. Instance admin and user sessions only.
 */
export function searchDirectoryUsers(query: string) {
  return api<DirectoryUserList>(`${base}/directory/users?query=${encodeURIComponent(query)}`).then(
    (r) => r.users,
  );
}

/** The directory search behind "Add people" and the project-creator picker. Empty asks nothing. */
export const directoryUsersQueryOptions = (query: string) =>
  queryOptions({
    queryKey: ['directory', 'users', query],
    queryFn: () => (query.trim() ? searchDirectoryUsers(query.trim()) : Promise.resolve([])),
  });

/**
 * Whether the instance's two-step policy (`instanceSettingsQueryOptions`)
 * currently requires it of this person.
 */
export function mfaRequiredByPolicy(
  policy: Pick<InstanceSettings, 'requireMfa'>,
  user: Pick<AdminUser, 'instanceRole'>,
): boolean {
  return (
    policy.requireMfa === 'everyone' ||
    (policy.requireMfa === 'admins' && user.instanceRole === 'admin')
  );
}

/**
 * The project roles a person can be invited into, in the order offered.
 * Custom roles need the project roles list, which this client does not read
 * yet; a built-in the instance hides is left out of every picker, `admin`
 * excepted, since it can never be hidden.
 */
export const assignableProjectRoles = ['admin', 'member', 'viewer'] as const;
export type AssignableProjectRole = (typeof assignableProjectRoles)[number];
