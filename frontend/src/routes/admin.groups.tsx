import { useMemo } from 'react'
import { createFileRoute } from '@tanstack/react-router'
import { ComingSoon } from '@/components/platform'
import { requireSession } from '@/lib/guard'
import { useHeader, type Crumb } from '@/lib/header'
import { m } from '@/paraglide/messages'

// Built by TF-08; the navigation reaches it already.
export const Route = createFileRoute('/admin/groups')({
  beforeLoad: ({ location }) => requireSession(location.href),
  component: AdminGroupsPage,
})

function AdminGroupsPage() {
  const crumbs: Crumb[] = useMemo(() => [{ label: m.shell_nav_groups() }], [])
  useHeader(crumbs)
  return <ComingSoon title={m.shell_nav_groups()} />
}
