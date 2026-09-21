import { useMemo } from 'react'
import { Outlet, createFileRoute } from '@tanstack/react-router'
import { useSuspenseQuery } from '@tanstack/react-query'
import { Spinner } from '@/components/primitive'
import { ProjectChip, ProjectMenu, RouteError, useProjectChoice } from '@/components/platform'
import { permissionsQueryOptions, projectQueryOptions, projectsQueryOptions } from '@/lib/api'
import { requireSession } from '@/lib/guard'
import { useLeadingCrumb } from '@/lib/header'
import { rememberProject } from '@/lib/project'
import { useSession } from '@/lib/session'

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
    ])
    rememberProject(project.slug)
  },
  pendingComponent: () => <Spinner className="text-accent" />,
  // Every page inside a project loads through here, so a failure of any of
  // them lands on this match: the same screen the router shows everywhere
  // else, rather than a bare sentence with no way on.
  errorComponent: RouteError,
  component: ProjectLayout,
})

function ProjectLayout() {
  const { project: ref } = Route.useParams()
  const { data: project } = useSuspenseQuery(projectQueryOptions(ref))
  const { data: projects } = useSuspenseQuery(projectsQueryOptions)
  const choose = useProjectChoice()
  const canCreate = useSession()?.user.canCreateProjects ?? false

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
  )
  useLeadingCrumb(crumb)

  return <Outlet />
}
