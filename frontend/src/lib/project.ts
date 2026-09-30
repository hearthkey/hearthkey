import { useQuery } from '@tanstack/react-query';
import type { QueryClient } from '@tanstack/react-query';
import { redirect, useSearch } from '@tanstack/react-router';
import { permissionsQueryOptions, projectQueryOptions, projectsQueryOptions } from './api';
import type { Project } from './api';
import { can } from './can';

/**
 * Which project the app is in, and which one it should open next time.
 *
 * The last project opened is a per-browser convenience, nothing more: it saves
 * a click for someone who works in one project, and losing it costs a click.
 * It is never a credential and never decides what anyone may see. It is kept
 * with the time it was last used, and a project page reached without
 * `?project=` resumes it only while that is recent; after a longer break the
 * picker asks again, so nobody lands in a project they have long left.
 */
const storageKey = 'hearthkey.project';

/** How long after its last use a project page without `?project=` still resumes it. */
export const resumeWindowMs = 12 * 60 * 60 * 1000;

/** What `localStorage` holds under the key: the slug and when it was last used. */
interface RememberedProject {
  slug: string;
  at: number;
}

function remembered(): RememberedProject | null {
  try {
    const value: unknown = JSON.parse(localStorage.getItem(storageKey) ?? 'null');
    if (typeof value !== 'object' || value === null) return null;
    const { slug, at } = value as Partial<RememberedProject>;
    return typeof slug === 'string' && slug !== '' && typeof at === 'number' ? { slug, at } : null;
  } catch {
    // A private window or blocked site data, or something else under the key:
    // there is simply no memory.
    return null;
  }
}

/** The project last opened, however long ago: for ordering lists, never for opening one. */
export function lastProject(): string | null {
  return remembered()?.slug ?? null;
}

/** The project last opened, while it was opened recently enough to go back into unasked. */
export function resumableProject(now = Date.now()): string | null {
  const last = remembered();
  return last && now - last.at < resumeWindowMs ? last.slug : null;
}

export function rememberProject(slug: string) {
  try {
    localStorage.setItem(storageKey, JSON.stringify({ slug, at: Date.now() }));
  } catch {
    // As above: remembering is optional.
  }
}

export function forgetProject() {
  try {
    localStorage.removeItem(storageKey);
  } catch {
    // Nothing was remembered, then.
  }
}

/**
 * The page a project opens on: its secrets, at the root folder, every
 * environment shown. A project with no environments yet lands there too, on
 * the table's empty state. The project is the `?project=` search parameter of
 * every page under it, as Google Cloud's console has it, so the path names the
 * page and the parameter names whose.
 */
export function projectHome(project: Pick<Project, 'slug'>) {
  return {
    to: '/secrets/$',
    params: { _splat: '' },
    search: { project: project.slug },
  } as const;
}

/** The project to open with no page in mind: the last one, else the only one. */
export function chooseProject(projects: Project[]): Project | undefined {
  const remembered = lastProject();
  return (
    projects.find((p) => p.id === remembered || p.slug === remembered) ??
    (projects.length === 1 ? projects[0] : undefined)
  );
}

/** A `?project=` value as the router hands it over: a non-empty string, else nothing. */
export function projectParam(value: unknown): string | undefined {
  return typeof value === 'string' && value !== '' ? value : undefined;
}

/**
 * A project page's own guard, for the pages whose subjects carry no conditions
 * (`member`, `role`, `project`): someone who cannot see the page is sent to the
 * project's secrets page rather than shown an empty one. A page made of tabs
 * names every tab's subject, and any one of them is enough to open it. This
 * only keeps the UI honest; the server refuses the requests behind it either
 * way.
 */
export async function requireProjectAccess(
  queryClient: QueryClient,
  ref: string,
  subject: string | string[],
  action: string,
) {
  const [project, permissions] = await Promise.all([
    queryClient.ensureQueryData(projectQueryOptions(ref)),
    queryClient.ensureQueryData(permissionsQueryOptions(ref)),
  ]);
  const subjects = Array.isArray(subject) ? subject : [subject];
  if (!subjects.some((s) => can(permissions.permissions, s, action))) {
    throw redirect({ ...projectHome(project), replace: true });
  }
}

/**
 * The project the shell should show: the one the address names, or the one a
 * project page without `?project=` would resume, when the page belongs to no
 * project (the project list, identities, the administration pages).
 */
export function useProjectContext() {
  const search = useSearch({ strict: false }) as { project?: unknown };
  const named = projectParam(search.project);
  const projects = useQuery(projectsQueryOptions).data ?? [];
  const ref = named ?? resumableProject() ?? undefined;
  const project = ref ? projects.find((p) => p.id === ref || p.slug === ref) : undefined;
  return { projects, project, inProject: named !== undefined };
}
