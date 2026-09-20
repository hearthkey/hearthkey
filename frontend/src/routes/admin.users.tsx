import { useMemo } from 'react'
import { createFileRoute } from '@tanstack/react-router'
import { ComingSoon } from '@/components/platform'
import { requireInstanceAdmin } from '@/lib/guard'
import { useHeader, type Crumb } from '@/lib/header'
import { m } from '@/paraglide/messages'

// Built by TF-07; the navigation reaches it already.
export const Route = createFileRoute('/admin/users')({
  beforeLoad: ({ location }) => requireInstanceAdmin(location.href),
  component: AdminUsersPage,
})

function AdminUsersPage() {
  const crumbs: Crumb[] = useMemo(() => [{ label: m.shell_nav_users() }], [])
  useHeader(crumbs)
  return <ComingSoon title={m.shell_nav_users()} />
}
