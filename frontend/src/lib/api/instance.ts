import { queryOptions } from '@tanstack/react-query';
import { api, base, post, send } from './client';
import { fetchAll } from './paging';
import { projectPath } from './projects';
import type {
  AdminProject,
  CreateInstancePrivilegeRequest,
  DirectoryUserList,
  InstancePrivilege,
  InstanceSettings,
  Project,
  Rule,
  UpdateInstanceSettingsRequest,
} from './types';

// Instance-wide administration (P2 §6, §8): the two-step verification
// requirement, which built-in roles are hidden everywhere, who besides an
// instance admin may create a project, and the admin's view of every
// project. One area file for the whole of /admin/settings and /admin/projects
// (TF-09): they are one task and share these instance-admin-only routes.

export const instanceSettingsQueryOptions = queryOptions({
  queryKey: ['instance-settings'],
  queryFn: () => api<InstanceSettings>(`${base}/instance/settings`),
});

/** Either field alone; the server replaces hiddenBuiltInRoles whole. */
export function updateInstanceSettings(input: UpdateInstanceSettingsRequest) {
  return send<InstanceSettings>('PATCH', `${base}/instance/settings`, input);
}

export const instancePrivilegesQueryOptions = queryOptions({
  queryKey: ['instance-privileges'],
  queryFn: () => fetchAll<InstancePrivilege>(`${base}/instance/privileges`, 'privileges'),
});

/** The only document the server accepts today (P2 §8): create a project. */
const createProjectDocument: Rule[] = [{ subject: 'project', action: ['create'] }];

export function createInstancePrivilege(
  input: Omit<CreateInstancePrivilegeRequest, 'permissions'>,
) {
  const body: CreateInstancePrivilegeRequest = { ...input, permissions: createProjectDocument };
  return post<InstancePrivilege>(`${base}/instance/privileges`, body);
}

export function deleteInstancePrivilege(id: string) {
  return send<void>('DELETE', `${base}/instance/privileges/${encodeURIComponent(id)}`);
}

/** At most 10 matches, per the contract; instance admin and user sessions only. */
export const directoryUsersQueryOptions = (query: string) =>
  queryOptions({
    queryKey: ['directory', 'users', query],
    queryFn: () =>
      query.trim()
        ? api<DirectoryUserList>(
            `${base}/directory/users?query=${encodeURIComponent(query.trim())}`,
          ).then((r) => r.users)
        : Promise.resolve([]),
  });

/** Every project, including deleted ones. Instance admin only (P2 §1, ?all=true). */
export const allProjectsQueryOptions = queryOptions({
  queryKey: ['projects', 'all'],
  queryFn: () => fetchAll<AdminProject>(`${base}/projects`, 'projects', { all: 'true' }),
});

export function joinProject(project: string) {
  return post<void>(`${projectPath(project)}:join`);
}

export function restoreProject(project: string, slug?: string) {
  return post<Project>(`${projectPath(project)}:restore`, slug ? { slug } : undefined);
}
