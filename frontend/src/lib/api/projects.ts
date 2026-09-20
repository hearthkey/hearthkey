import { queryOptions } from '@tanstack/react-query'
import type { Rule } from '../can'
import { api, base } from './client'

// Projects and environments. Every project route takes an id or a slug; a
// caller who is not a member gets 404 project_not_found on all of them.

export interface Environment {
  id: string
  name: string
  slug: string
  position: number
  createdAt: string
  updatedAt: string
}

export interface Project {
  id: string
  name: string
  slug: string
  description: string
  enforceMfa: boolean
  /** In position order. */
  environments: Environment[]
  /** The caller's role slugs here; custom roles by slug. */
  roles: string[]
  /** Group slugs the access comes through; empty when it is direct. */
  viaGroups: string[]
  isMember: boolean
  deletedAt: string | null
  createdAt: string
  updatedAt: string
}

/** The caller's own rules in one project, already resolved by the server. */
export interface ProjectPermissions {
  permissions: Rule[]
  roles: string[]
}

/**
 * Every query about one project is keyed under it, so a project's rows are
 * never served to another and one project's mutations invalidate only its own
 * keys. The prefix is whatever the route carries, an id or a slug.
 */
export const projectKey = (project: string, ...rest: unknown[]) => ['project', project, ...rest]

export const projectPath = (project: string) => `${base}/projects/${encodeURIComponent(project)}`

export const environmentPath = (project: string, env: string) =>
  `${projectPath(project)}/environments/${encodeURIComponent(env)}`

/** Every project the caller is a member of. */
export const projectsQueryOptions = queryOptions({
  queryKey: ['projects'],
  queryFn: () =>
    api<{ projects: Project[]; nextCursor: string | null }>(`${base}/projects`).then(
      (r) => r.projects,
    ),
})

export const projectQueryOptions = (project: string) =>
  queryOptions({
    queryKey: projectKey(project),
    queryFn: () => api<Project>(projectPath(project)),
  })

export const permissionsQueryOptions = (project: string) =>
  queryOptions({
    queryKey: projectKey(project, 'permissions'),
    queryFn: () => api<ProjectPermissions>(`${projectPath(project)}/permissions`),
  })
