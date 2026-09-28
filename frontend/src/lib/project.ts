import { useQuery } from '@tanstack/react-query';
import type { QueryClient } from '@tanstack/react-query';
import { redirect, useParams } from '@tanstack/react-router';
import { permissionsQueryOptions, projectQueryOptions, projectsQueryOptions } from './api';
import type { Project } from './api';
import { can } from './can';

/**
 * Which project the app is in, and which one it should open next time.
 *
 * The last project opened is a per-browser convenience, nothing more: it saves
 * a click for someone who works in one project, and losing it costs a click.
 * It is never a credential and never decides what anyone may see.
 */
const storageKey = 'hearthkey.project';

export function lastProject(): string | null {
  try {
    return localStorage.getItem(storageKey);
  } catch {
    // A private window or blocked site data: there is simply no memory.
    return null;
  }
}

export function rememberProject(slug: string) {
  try {
    localStorage.setItem(storageKey, slug);
  } catch {
    // As above: remembering is optional.
  }
}

/**
 * The page a project opens on: its secrets, at the root folder, every
 * environment shown. A project with no environments yet lands there too, on
 * the table's empty state.
 */
export function projectHome(project: Pick<Project, 'slug'>) {
  return {
    to: '/projects/$project/secrets/$',
    params: { project: project.slug, _splat: '' },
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

/**
 * Where `/` and `/secrets` send someone: into a project when there is an
 * obvious one, else to the list. A fresh instance has no projects at all until
 * an admin creates one.
 */
export async function landingRedirect(queryClient: QueryClient) {
  const projects = await queryClient.ensureQueryData(projectsQueryOptions);
  const project = chooseProject(projects);
  return redirect(
    project ? { ...projectHome(project), replace: true } : { to: '/projects', replace: true },
  );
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
 * The project the shell should show: the one the route is in, or the one last
 * opened when the page belongs to no project (the project list, identities,
 * the administration pages).
 */
export function useProjectContext() {
  const params = useParams({ strict: false }) as { project?: string };
  const projects = useQuery(projectsQueryOptions).data ?? [];
  const ref = params.project ?? lastProject() ?? undefined;
  const project = ref ? projects.find((p) => p.id === ref || p.slug === ref) : undefined;
  return { projects, project, inProject: params.project !== undefined };
}
