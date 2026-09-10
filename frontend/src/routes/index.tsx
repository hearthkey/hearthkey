import { createFileRoute, redirect } from '@tanstack/react-router'
import { requireSession } from '@/lib/guard'

// The secrets table is the home page.
export const Route = createFileRoute('/')({
  beforeLoad: async ({ location }) => {
    await requireSession(location.href)
    throw redirect({ to: '/secrets', replace: true })
  },
})
