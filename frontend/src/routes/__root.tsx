import { Link, Outlet, createRootRouteWithContext, useNavigate } from '@tanstack/react-router'
import type { QueryClient } from '@tanstack/react-query'
import { Devtools } from '@/components/Devtools'
import { Ember } from '@/components/ui'
import { logout } from '@/lib/api'
import { forgetSession, verifyStoredSession } from '@/lib/guard'
import { useSession, userLabel } from '@/lib/session'

interface RouterContext {
  queryClient: QueryClient
}

export const Route = createRootRouteWithContext<RouterContext>()({
  // Settle a restored session before any page renders, so the header and
  // the guards agree on who is signed in.
  beforeLoad: () => verifyStoredSession(),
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
  const session = useSession()
  const navigate = useNavigate()

  async function signOut() {
    try {
      await logout()
    } catch {
      // The token may already be gone; forgetting it locally is what matters.
    }
    forgetSession()
    void navigate({ to: '/login', search: {} })
  }

  return (
    <div className="flex min-h-screen flex-col">
      <header className="border-b border-stone-200 dark:border-stone-800">
        <nav className="mx-auto flex max-w-5xl items-center gap-6 px-6 py-4">
          <Link to="/" className="flex items-center gap-2 font-semibold tracking-tight">
            <Ember />
            Hearthkey
          </Link>
          {session ? (
            <div className="ml-auto flex items-center gap-4 text-sm">
              <span className="text-stone-500">{userLabel(session.user)}</span>
              <button
                type="button"
                onClick={signOut}
                className="rounded-md px-2 py-1 text-stone-700 hover:bg-stone-100 dark:text-stone-300 dark:hover:bg-stone-800"
              >
                Sign out
              </button>
            </div>
          ) : null}
        </nav>
      </header>
      <main className="mx-auto w-full max-w-5xl flex-1 px-6 py-10">
        <Outlet />
      </main>
      <Devtools />
    </div>
  )
}
