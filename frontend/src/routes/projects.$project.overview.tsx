import { useMemo } from 'react'
import { createFileRoute } from '@tanstack/react-router'
import { ComingSoon } from '@/components/platform'
import { useHeader, type Crumb } from '@/lib/header'
import { m } from '@/paraglide/messages'

// Built by TF-04; the navigation reaches it already.
export const Route = createFileRoute('/projects/$project/overview')({
  component: OverviewPage,
})

function OverviewPage() {
  const crumbs: Crumb[] = useMemo(() => [{ label: m.shell_nav_overview() }], [])
  useHeader(crumbs)
  return <ComingSoon title={m.shell_nav_overview()} />
}
