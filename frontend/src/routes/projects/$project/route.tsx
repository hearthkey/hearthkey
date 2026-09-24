import { useMemo } from 'react';
import { Link, Outlet, createFileRoute } from '@tanstack/react-router';
import type { ErrorComponentProps } from '@tanstack/react-router';
import { useSuspenseQuery } from '@tanstack/react-query';
import { Button, Spinner } from '@/components/primitive';
import { ProjectChip, ProjectMenu, RouteError, useProjectChoice } from '@/components/platform';
import {
  ApiError,
  permissionsQueryOptions,
  projectQueryOptions,
  projectsQueryOptions,
} from '@/lib/api';
import { requireSession } from '@/lib/guard';
import { useLeadingCrumb } from '@/lib/header';
import { rememberProject } from '@/lib/project';
import { useSession } from '@/lib/session';
import { m } from '@/paraglide/messages';

/**
 * Everything inside one project. The project, its environments and the
 * caller's own permissions are loaded once here, so the pages under it read
 * them from the cache, and the project crumb is supplied once for all of them.
 */
export const Route = createFileRoute('/projects/$project')({
  beforeLoad: ({ location }) => requireSession(location.href),
  loader: async ({ context, params }) => {
    const [project] = await Promise.all([
      context.queryClient.ensureQueryData(projectQueryOptions(params.project)),
      context.queryClient.ensureQueryData(permissionsQueryOptions(params.project)),
      context.queryClient.ensureQueryData(projectsQueryOptions),
    ]);
    rememberProject(project.slug);
  },
  pendingComponent: () => <Spinner className="text-accent" />,
  errorComponent: ProjectError,
  component: ProjectLayout,
});

/**
 * Every page inside a project loads through this match, so a failure of any of
 * them lands here. One of them is not a failure of the page at all: a project
 * that enforces two-step verification answers 403 `mfa_required_for_project`
 * on every route under it to a session that signed in with a password alone,
 * and the way out is a second step on the account rather than a retry.
 * Everything else is the screen the router shows everywhere.
 */
function ProjectError(props: ErrorComponentProps) {
  if (props.error instanceof ApiError && props.error.code === 'mfa_required_for_project') {
    return <MfaRequiredPanel />;
  }
  return <RouteError {...props} />;
}

function MfaRequiredPanel() {
  return (
    <section className="max-w-xl space-y-3 rounded-lg border border-border bg-container p-6">
      <h1 className="text-[15px] font-semibold">{m.project_mfa_required_title()}</h1>
      <p className="text-sm leading-relaxed text-accent">{m.project_mfa_required_body()}</p>
      <Button variant="primary" render={<Link to="/account" hash="security" />}>
        {m.project_mfa_required_link()}
      </Button>
    </section>
  );
}

function ProjectLayout() {
  const { project: ref } = Route.useParams();
  const { data: project } = useSuspenseQuery(projectQueryOptions(ref));
  const { data: projects } = useSuspenseQuery(projectsQueryOptions);
  const choose = useProjectChoice();
  const canCreate = useSession()?.user.canCreateProjects ?? false;

  const crumb = useMemo(
    () => ({
      label: (
        <>
          <ProjectChip slug={project.slug} />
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

  return <Outlet />;
}
