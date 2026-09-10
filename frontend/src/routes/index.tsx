import { createFileRoute } from '@tanstack/react-router'
import { useSuspenseQuery } from '@tanstack/react-query'
import { statusQueryOptions } from '@/lib/api'
import { requireSession } from '@/lib/guard'
import { useSession, userLabel } from '@/lib/session'
import { StatusCard } from '@/components/StatusCard'

export const Route = createFileRoute('/')({
  beforeLoad: ({ location }) => requireSession(location.href),
  loader: ({ context }) => context.queryClient.ensureQueryData(statusQueryOptions),
  pendingComponent: () => <p className="text-stone-500">Contacting server…</p>,
  errorComponent: ({ error }) => (
    <div className="rounded-lg border border-red-300 bg-red-50 p-4 text-red-800 dark:border-red-900 dark:bg-red-950 dark:text-red-200">
      <p className="font-medium">Could not reach the server.</p>
      <p className="mt-1 font-mono text-sm">
        {error instanceof Error ? error.message : String(error)}
      </p>
    </div>
  ),
  component: HomePage,
})

function HomePage() {
  const { data } = useSuspenseQuery(statusQueryOptions)
  const session = useSession()
  return (
    <section className="space-y-6">
      <div>
        <h1 className="text-2xl font-semibold tracking-tight">
          {session ? `Signed in as ${userLabel(session.user)}` : 'Server status'}
        </h1>
        <p className="text-sm text-stone-500">
          The secrets table lands here next. For now, the server's status.
        </p>
      </div>
      <StatusCard status={data} />
    </section>
  )
}
