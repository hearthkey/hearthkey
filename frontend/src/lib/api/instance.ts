import { queryOptions } from '@tanstack/react-query';
import { api, base, post, send } from './client';
import { fetchAll } from './paging';
import { projectPath } from './projects';
import type {
  AdminProject,
  CreateInstancePrivilegeRequest,
  InstancePrivilege,
  InstanceSettings,
  Project,
  Rule,
  UpdateInstanceSettingsRequest,
} from './types';

// Instance-wide administration: the two-step verification
// requirement, which built-in roles are hidden everywhere, who besides an
// instance admin may create a project, and the admin's view of every
// project. One area file for the whole of /admin/settings and /admin/projects:
// they share these instance-admin-only routes.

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

/**
 * What an instance privilege can let someone create; the server accepts a
 * `create` rule on these subjects and nothing else.
 */
export const instanceGrantSubjects = ['project', 'identity', 'organization'] as const;

export type InstanceGrantSubject = (typeof instanceGrantSubjects)[number];

/** The document that lets its holder create each of `subjects`. */
export const instanceGrantDocument = (subjects: InstanceGrantSubject[]): Rule[] =>
  subjects.map((subject) => ({ subject, action: ['create'] }));

/** The subjects a privilege's document lets its holder create, in the order above. */
export function instanceGrantsOf(permissions: Rule[]): InstanceGrantSubject[] {
  return instanceGrantSubjects.filter((subject) =>
    permissions.some(
      (rule) =>
        !rule.inverted &&
        rule.subject === subject &&
        (Array.isArray(rule.action) ? rule.action : [rule.action]).includes('create'),
    ),
  );
}

export function createInstancePrivilege(input: CreateInstancePrivilegeRequest) {
  return post<InstancePrivilege>(`${base}/instance/privileges`, input);
}

export function deleteInstancePrivilege(id: string) {
  return send<void>('DELETE', `${base}/instance/privileges/${encodeURIComponent(id)}`);
}

/** Every project, including deleted ones. Instance admin only (`?all=true`). */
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
