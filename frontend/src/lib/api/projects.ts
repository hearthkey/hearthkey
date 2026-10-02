import { queryOptions } from '@tanstack/react-query';
import { api, base, post, send } from './client';
import { fetchAll } from './paging';
import { accessKey, accessPath } from './scope';
import type { AccessScope } from './scope';
import type {
  CreateEnvironmentRequest,
  CreateProjectRequest,
  Environment,
  Project,
  ProjectPermissions,
  UpdateEnvironmentRequest,
  UpdateProjectRequest,
} from './types';

// Projects and environments. Every project route takes an id or a slug; a
// caller who is not a member gets 404 project_not_found on all of them.

/**
 * Every query about one project is keyed under it, so a project's rows are
 * never served to another and one project's mutations invalidate only its own
 * keys. The prefix is whatever the route carries, an id or a slug.
 */
export const projectKey = (project: string, ...rest: unknown[]) => ['project', project, ...rest];

export const projectPath = (project: string) => `${base}/projects/${encodeURIComponent(project)}`;

export const environmentPath = (project: string, env: string) =>
  `${projectPath(project)}/environments/${encodeURIComponent(env)}`;

/** Every project the caller is a member of. */
export const projectsQueryOptions = queryOptions({
  queryKey: ['projects'],
  queryFn: () => fetchAll<Project>(`${base}/projects`, 'projects'),
});

export const projectQueryOptions = (project: string) =>
  queryOptions({
    queryKey: projectKey(project),
    queryFn: () => api<Project>(projectPath(project)),
  });

/** The caller's own rules in a project, or at an organization (`AccessScope`). */
export const permissionsQueryOptions = (project: AccessScope) =>
  queryOptions({
    queryKey: accessKey(project, 'permissions'),
    queryFn: () => api<ProjectPermissions>(`${accessPath(project)}/permissions`),
  });

/** The slug grammar every slug in this app shares: lowercase
 * letters, digits and hyphens, not starting or ending with one. Whether it
 * reads as a UUID is a server-side check this pattern cannot make. */
export const slugPattern = /^[a-z0-9]+(-[a-z0-9]+)*$/;

/** A first guess at a slug from a name, for the field to start from until the
 * caller edits it by hand. The server has the final say. */
export function slugify(name: string): string {
  return name
    .toLowerCase()
    .normalize('NFKD')
    .replace(/[\u0300-\u036f]/g, '')
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^-+|-+$/g, '')
    .slice(0, 64);
}

/** Empty, too long, or not that shape: what a slug field refuses before asking the server. */
export const isSlugInvalid = (slug: string): boolean =>
  slug.length === 0 || slug.length > 64 || !slugPattern.test(slug);

export const createProject = (input: CreateProjectRequest) =>
  post<Project>(`${base}/projects`, input);

export const updateProject = (project: string, input: UpdateProjectRequest) =>
  send<Project>('PATCH', projectPath(project), input);

/** Soft delete: needs the slug repeated, as the UI makes the caller type it. */
export const deleteProject = (project: string, slug: string) =>
  send<void>('DELETE', `${projectPath(project)}?confirm=${encodeURIComponent(slug)}`);

export const leaveProject = (project: string) => post<void>(`${projectPath(project)}:leave`);

export const createEnvironment = (project: string, input: CreateEnvironmentRequest) =>
  post<Environment>(`${projectPath(project)}/environments`, input);

export const updateEnvironment = (project: string, env: string, input: UpdateEnvironmentRequest) =>
  send<Environment>('PATCH', environmentPath(project, env), input);

/** Soft delete: identities reading from it get environment_not_found at once. */
export const deleteEnvironment = (project: string, env: string, slug: string) =>
  send<void>('DELETE', `${environmentPath(project, env)}?confirm=${encodeURIComponent(slug)}`);
