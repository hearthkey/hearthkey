import { useMemo } from 'react'
import { createFileRoute } from '@tanstack/react-router'
import { ComingSoon } from '@/components/platform'
import { requireInstanceAdmin } from '@/lib/guard'
import { useHeader, type Crumb } from '@/lib/header'
import { m } from '@/paraglide/messages'

// Built by TF-09; the navigation reaches it already.
export const Route = createFileRoute('/admin/settings')({
  beforeLoad: ({ location }) => requireInstanceAdmin(location.href),
  component: AdminSettingsPage,
})

function AdminSettingsPage() {
  const crumbs: Crumb[] = useMemo(() => [{ label: m.shell_nav_instance_settings() }], [])
  useHeader(crumbs)
  return <ComingSoon title={m.shell_nav_instance_settings()} />
}
