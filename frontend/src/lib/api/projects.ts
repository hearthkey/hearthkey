import { queryOptions } from '@tanstack/react-query';
import type { Rule } from '../can';
import { api, base, post, send } from './client';

// Projects and environments. Every project route takes an id or a slug; a
// caller who is not a member gets 404 project_not_found on all of them.

export interface Environment {
  id: string;
  name: string;
  slug: string;
  position: number;
  createdAt: string;
  updatedAt: string;
}

export interface Project {
  id: string;
  name: string;
  slug: string;
  description: string;
  /** Absent until TB-15 serves it; the settings page hides the toggle then. */
  enforceMfa?: boolean;
  /** In position order. */
  environments: Environment[];
  /** The caller's role slugs here; custom roles by slug. */
  roles: string[];
  /** Group slugs the access comes through; empty when it is direct. */
  viaGroups: string[];
  isMember: boolean;
  deletedAt: string | null;
  createdAt: string;
  updatedAt: string;
}

/** The caller's own rules in one project, already resolved by the server. */
export interface ProjectPermissions {
  permissions: Rule[];
  roles: string[];
}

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
  queryFn: () =>
    api<{ projects: Project[]; nextCursor: string | null }>(`${base}/projects`).then(
      (r) => r.projects,
    ),
});

export const projectQueryOptions = (project: string) =>
  queryOptions({
    queryKey: projectKey(project),
    queryFn: () => api<Project>(projectPath(project)),
  });

export const permissionsQueryOptions = (project: string) =>
  queryOptions({
    queryKey: projectKey(project, 'permissions'),
    queryFn: () => api<ProjectPermissions>(`${projectPath(project)}/permissions`),
  });

/** The slug grammar every slug in this design shares (D03, D07): lowercase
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

export interface NewEnvironmentInput {
  name: string;
  slug: string;
}

export interface NewProjectInput {
  name: string;
  /** Derived from the name on the server when left out. */
  slug?: string;
  description?: string;
  /** Either this, a starting list, or neither for the server's own default. */
  environments?: NewEnvironmentInput[];
  /** An existing project's environment names instead of a list. */
  environmentsFrom?: string;
}

export interface UpdateProjectInput {
  name?: string;
  slug?: string;
  description?: string;
  enforceMfa?: boolean;
}

export interface UpdateEnvironmentInput {
  name?: string;
  slug?: string;
  position?: number;
  /** With a slug change: rewrite roles and privileges that name the old one. */
  rewriteRules?: boolean;
}

export const createProject = (input: NewProjectInput) => post<Project>(`${base}/projects`, input);

export const updateProject = (project: string, input: UpdateProjectInput) =>
  send<Project>('PATCH', projectPath(project), input);

/** Soft delete: needs the slug repeated, as the UI makes the caller type it. */
export const deleteProject = (project: string, slug: string) =>
  send<void>('DELETE', `${projectPath(project)}?confirm=${encodeURIComponent(slug)}`);

export const leaveProject = (project: string) => post<void>(`${projectPath(project)}:leave`);

export const createEnvironment = (project: string, input: NewEnvironmentInput) =>
  post<Environment>(`${projectPath(project)}/environments`, input);

export const updateEnvironment = (project: string, env: string, input: UpdateEnvironmentInput) =>
  send<Environment>('PATCH', environmentPath(project, env), input);

/** Soft delete: identities reading from it get environment_not_found at once. */
export const deleteEnvironment = (project: string, env: string, slug: string) =>
  send<void>('DELETE', `${environmentPath(project, env)}?confirm=${encodeURIComponent(slug)}`);
