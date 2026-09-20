import { Outlet, createFileRoute } from '@tanstack/react-router'
import { FieldError, Spinner } from '@/components/primitive'
import { describeError, rolesQueryOptions } from '@/lib/api'
import { requireProjectAccess } from '@/lib/project'

/**
 * The project's roles: the list and the editor under it. The role list is
 * loaded once here, because both pages show it and a save from the editor
 * invalidates the same key.
 */
export const Route = createFileRoute('/projects/$project/roles')({
  beforeLoad: ({ context, params }) =>
    requireProjectAccess(context.queryClient, params.project, 'role', 'read'),
  loader: ({ context, params }) =>
    context.queryClient.ensureQueryData(rolesQueryOptions(params.project)),
  pendingComponent: () => <Spinner className="text-accent" />,
  errorComponent: ({ error }) => <FieldError>{describeError(error)}</FieldError>,
  component: () => <Outlet />,
})
