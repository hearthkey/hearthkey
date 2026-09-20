import { useMemo } from 'react'
import { createFileRoute } from '@tanstack/react-router'
import { ComingSoon } from '@/components/platform'
import { useHeader, type Crumb } from '@/lib/header'
import { requireProjectAccess } from '@/lib/project'
import { m } from '@/paraglide/messages'

// Built by TF-06; the navigation reaches it already.
export const Route = createFileRoute('/projects/$project/roles')({
  beforeLoad: ({ context, params }) =>
    requireProjectAccess(context.queryClient, params.project, 'role', 'read'),
  component: RolesPage,
})

function RolesPage() {
  const crumbs: Crumb[] = useMemo(() => [{ label: m.shell_nav_roles() }], [])
  useHeader(crumbs)
  return <ComingSoon title={m.shell_nav_roles()} />
}
