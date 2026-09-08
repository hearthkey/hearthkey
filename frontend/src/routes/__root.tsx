import { Link, Outlet, createRootRouteWithContext } from '@tanstack/react-router'
import type { QueryClient } from '@tanstack/react-query'
import { Devtools } from '@/components/Devtools'

interface RouterContext {
  queryClient: QueryClient
}

export const Route = createRootRouteWithContext<RouterContext>()({
  component: RootLayout,
  notFoundComponent: () => (
    <div className="p-8 text-stone-500">
      Nothing here.{' '}
      <Link to="/" className="text-ember-600 underline">
        Go home
      </Link>
    </div>
  ),
})

function RootLayout() {
  return (
    <div className="flex min-h-screen flex-col">
      <header className="border-b border-stone-200 dark:border-stone-800">
        <nav className="mx-auto flex max-w-5xl items-center gap-6 px-6 py-4">
          <Link to="/" className="flex items-center gap-2 font-semibold tracking-tight">
            <span className="inline-block size-2.5 rounded-full bg-ember" />
            Hearthkey
          </Link>
          <Link
            to="/"
            className="text-sm text-stone-500 hover:text-stone-900 dark:hover:text-stone-100"
            activeProps={{ className: 'text-stone-900 dark:text-stone-100' }}
            activeOptions={{ exact: true }}
          >
            Status
          </Link>
        </nav>
      </header>
      <main className="mx-auto w-full max-w-5xl flex-1 px-6 py-10">
        <Outlet />
      </main>
      <Devtools />
    </div>
  )
}
