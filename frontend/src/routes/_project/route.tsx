import { useMemo } from 'react';
import { Outlet, createFileRoute, redirect, retainSearchParams } from '@tanstack/react-router';
import type { ErrorComponentProps } from '@tanstack/react-router';
import { useSuspenseQuery } from '@tanstack/react-query';
import { Spinner } from '@/components/primitive';
import { ProjectChip, ProjectMenu, RouteError, useProjectChoice } from '@/components/platform';
import {
  ApiError,
  permissionsQueryOptions,
  projectQueryOptions,
  projectsQueryOptions,
} from '@/lib/api';
import { requireSession } from '@/lib/guard';
import { useLeadingCrumb } from '@/lib/header';
import { forgetProject, projectParam, rememberProject, resumableProject } from '@/lib/project';
import { useSession } from '@/lib/session';
import { ProjectPicker, ProjectUnavailable } from './-components/ProjectPicker';

/**
 * Everything inside one project. The project is the `?project=` search
 * parameter rather than a segment of the path (`/secrets?project=homelab`),
 * and every link between the pages under here keeps it without naming it.
 * The project, its environments and the caller's own permissions are loaded
 * once here, before any page's own guard or loader runs, so the pages under
 * it read them from the cache and find the project in their route context,
 * and the project crumb is supplied once for all of them.
 */
export const Route = createFileRoute('/_project')({
  validateSearch: (search: Record<string, unknown>): { project?: string } => ({
    project: projectParam(search.project),
  }),
  search: { middlewares: [retainSearchParams(['project'])] },
  beforeLoad: async ({ context, location, search }) => {
    await requireSession(location.href);
    // No project named: the one last opened, if that was recently, is named
    // for the page (the sidebar's links name none), else the picker is shown
    // in its place and comes back to this same address.
    if (!search.project) {
      const resume = resumableProject();
      if (!resume) throw new ProjectUnavailable();
      throw redirect({
        to: location.pathname,
        search: { ...location.search, project: resume },
        replace: true,
      });
    }
    try {
      const [project] = await Promise.all([
        context.queryClient.ensureQueryData(projectQueryOptions(search.project)),
        context.queryClient.ensureQueryData(permissionsQueryOptions(search.project)),
        context.queryClient.ensureQueryData(projectsQueryOptions),
      ]);
      rememberProject(project.slug);
    } catch (e) {
      // The server answers a project the caller is not in exactly as one that
      // does not exist, so this one code covers both.
      if (e instanceof ApiError && e.code === 'project_not_found') {
        // Gone, or no longer the caller's: not one to resume either.
        if (resumableProject() === search.project) forgetProject();
        throw new ProjectUnavailable(search.project);
      }
      throw e;
    }
    return { project: search.project };
  },
  pendingComponent: () => <Spinner className="text-accent" />,
  errorComponent: ProjectError,
  component: ProjectLayout,
});

/**
 * Every page inside a project loads through this match, so a failure of any of
 * them lands here. A project that is missing from the address, or not one the
 * caller can open, is not a failure of the page at all but a choice still to
 * make, so the picker stands in for the page. Everything else is the screen
 * the router shows everywhere, which also turns a refusal at the project's
 * organization's door into a page that says how to get through it.
 */
function ProjectError(props: ErrorComponentProps) {
  if (props.error instanceof ProjectUnavailable) {
    return <ProjectPicker missing={props.error.project} />;
  }
  return <RouteError {...props} />;
}

function ProjectLayout() {
  const { project: ref } = Route.useRouteContext();
  const { data: project } = useSuspenseQuery(projectQueryOptions(ref));
  const { data: projects } = useSuspenseQuery(projectsQueryOptions);
  const choose = useProjectChoice();
  const canCreate = useSession()?.user.canCreateProjects ?? false;

  const crumb = useMemo(
    () => ({
      label: (
        <>
          <ProjectChip color={project.color} />
          <bdi className="truncate">{project.name}</bdi>
        </>
      ),
      menu: (
        <ProjectMenu
          current={project}
          projects={projects}
          canCreate={canCreate}
          onChoose={choose}
        />
      ),
    }),
    [project, projects, canCreate, choose],
  );
  useLeadingCrumb(crumb);

  // Choosing another project changes only the search parameter, so the page
  // would stay mounted with state seeded from the old project; start it anew.
  return <Outlet key={project.id} />;
}
