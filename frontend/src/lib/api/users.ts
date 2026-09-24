import { queryOptions } from '@tanstack/react-query';
import { api, base, post, send } from './client';

/**
 * Administration: users, invitations and password resets (D04). Every route
 * here needs the instance `member` permission, which only an instance admin
 * holds; the route guard keeps this app from ever calling it as anyone else.
 */

/** How a user's group shows up on their own row: enough to name and link it. */
export interface UserGroupRef {
  id: string;
  slug: string;
  name: string;
}

export interface AdminUser {
  id: string;
  email: string;
  firstName: string;
  lastName: string;
  displayName: string;
  /** Server-computed: what to show. Empty for an invited person who has not chosen one yet. */
  name: string;
  photoUrl: string | null;
  status: 'invited' | 'active' | 'disabled';
  instanceRole: 'admin' | 'member';
  canCreateProjects: boolean;
  mfa: { totp: boolean; passkeys: number };
  groups: UserGroupRef[];
  inviteExpiresAt: string | null;
  lastLoginAt: string | null;
  createdAt: string;
  updatedAt: string;
}

const usersPath = (id: string) => `${base}/users/${encodeURIComponent(id)}`;

/**
 * Every user on the instance. The page filters and searches this list itself
 * (as the secrets page narrows one already-loaded folder): a homelab-scale
 * instance does not need the server's own `status`, `role` and `search` query
 * parameters yet, though they exist in the contract for when it does. The
 * list itself is still paged server-side, so the client-side search would
 * otherwise miss anyone past the first page; this follows `nextCursor` until
 * it runs out, capped well past any real instance so a server that never
 * stops paging fails loudly instead of looping forever.
 */
const maxUserPages = 50;

export const usersQueryOptions = queryOptions({
  queryKey: ['users'],
  queryFn: async () => {
    const users: AdminUser[] = [];
    let cursor: string | null = null;
    for (let page = 0; page < maxUserPages; page++) {
      const qs: string = cursor ? `?cursor=${encodeURIComponent(cursor)}` : '';
      const r: { users: AdminUser[]; nextCursor: string | null } = await api(`${base}/users${qs}`);
      users.push(...r.users);
      cursor = r.nextCursor;
      if (!cursor) return users;
    }
    throw new Error(`the user list did not end after ${maxUserPages} pages`);
  },
});

export interface InviteProjectGrant {
  project: string;
  roles: string[];
}

export interface InviteInput {
  email: string;
  instanceRole: 'admin' | 'member';
  groups: string[];
  projects: InviteProjectGrant[];
  sendMail: boolean;
}

/**
 * What an invitation, a resend or a password reset answers. The link is
 * shown once: nothing here is ever written into a query's cache, only into a
 * mutation's own (uncached) result.
 */
export interface LinkResult {
  link: string;
  linkExpiresAt: string;
  mailSent: boolean;
}

export function inviteUser(input: InviteInput) {
  return post<{ user: AdminUser } & LinkResult>(`${base}/users`, input);
}

export function resendInvite(id: string, sendMail: boolean) {
  return post<LinkResult>(`${usersPath(id)}:resend-invite`, { sendMail });
}

export function sendPasswordReset(id: string, sendMail: boolean) {
  return post<LinkResult>(`${usersPath(id)}:reset-password`, { sendMail });
}

export function updateUserInstanceRole(id: string, instanceRole: 'admin' | 'member') {
  return send<AdminUser>('PATCH', usersPath(id), { instanceRole });
}

export function setUserStatus(id: string, status: 'active' | 'disabled') {
  return send<AdminUser>('PATCH', usersPath(id), { status });
}

/** Anonymises the account; the row stays because history still refers to it. */
export function deleteUser(id: string, email: string) {
  return send<void>('DELETE', `${usersPath(id)}?confirm=${encodeURIComponent(email)}`);
}

export function removeUserPhoto(id: string) {
  return send<void>('DELETE', `${usersPath(id)}/photo`);
}

/** Removes every factor and recovery code and revokes their sessions (D06). */
export function resetUserMfa(id: string) {
  return post<void>(`${usersPath(id)}:reset-mfa`);
}

/**
 * The two-step policy and which built-in project roles are hidden everywhere
 * (D06 enforcement; D15's roles page). Read-only from this page: `TF-09`'s
 * instance settings page is where an admin changes them.
 */
export interface InstancePolicy {
  requireMfa: 'off' | 'admins' | 'everyone';
  hiddenBuiltInRoles: string[];
}

export const instancePolicyQueryOptions = queryOptions({
  queryKey: ['instance-settings'],
  queryFn: () =>
    api<
      InstancePolicy & { usersWithoutMfa: number; hiddenRoleAssignments: Record<string, number> }
    >(`${base}/instance/settings`),
});

/** Whether the instance's two-step policy currently requires it of this person. */
export function mfaRequiredByPolicy(
  policy: InstancePolicy,
  user: Pick<AdminUser, 'instanceRole'>,
): boolean {
  return (
    policy.requireMfa === 'everyone' ||
    (policy.requireMfa === 'admins' && user.instanceRole === 'admin')
  );
}

/**
 * Existing groups, read-only, for the invite dialog's group picker. Creating
 * and managing groups themselves is `TF-08`'s `/admin/groups` page.
 */
export const groupOptionsQueryOptions = queryOptions({
  queryKey: ['groups'],
  queryFn: () => api<{ groups: UserGroupRef[] }>(`${base}/groups`).then((r) => r.groups),
});

/**
 * The project roles a person can be invited into, in the order offered.
 * Custom roles need the project roles list (`TF-06`'s roles editor); D15
 * says a built-in the instance hides is left out of every picker, `admin`
 * excepted, since it can never be hidden.
 */
export const assignableProjectRoles = ['admin', 'member', 'viewer'] as const;
export type AssignableProjectRole = (typeof assignableProjectRoles)[number];
