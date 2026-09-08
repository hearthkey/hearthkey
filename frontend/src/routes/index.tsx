import { createFileRoute } from '@tanstack/react-router'
import { useSuspenseQuery } from '@tanstack/react-query'
import { statusQueryOptions } from '@/lib/api'
import { StatusCard } from '@/components/StatusCard'

export const Route = createFileRoute('/')({
  loader: ({ context }) => context.queryClient.ensureQueryData(statusQueryOptions),
  pendingComponent: () => <p className="text-stone-500">Contacting server…</p>,
  errorComponent: ({ error }) => (
    <div className="rounded-lg border border-red-300 bg-red-50 p-4 text-red-800 dark:border-red-900 dark:bg-red-950 dark:text-red-200">
      <p className="font-medium">Could not reach the server.</p>
      <p className="mt-1 font-mono text-sm">
        {error instanceof Error ? error.message : String(error)}
      </p>
      <p className="mt-2 text-sm">
        In development, the Vite dev server proxies <code>/api</code> to the backend on port 8080.
        Start it with <code>make backend</code>.
      </p>
    </div>
  ),
  component: HomePage,
})

function HomePage() {
  const { data } = useSuspenseQuery(statusQueryOptions)
  return (
    <section className="space-y-6">
      <div>
        <h1 className="text-2xl font-semibold tracking-tight">Server status</h1>
        <p className="text-sm text-stone-500">Refreshes every 15 seconds.</p>
      </div>
      <StatusCard status={data} />
    </section>
  )
}
