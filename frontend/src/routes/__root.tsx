import { useEffect } from 'react'
import {
  Link,
  Outlet,
  createRootRouteWithContext,
  useLocation,
  useNavigate,
} from '@tanstack/react-router'
import type { QueryClient } from '@tanstack/react-query'
import { AccountMenu } from '@/components/AccountMenu'
import { Devtools } from '@/components/Devtools'
import { Ember } from '@/components/ui'
import { verifyStoredSession } from '@/lib/guard'
import { useSession } from '@/lib/session'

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
        Go to secrets
      </Link>
    </div>
  ),
})

const publicPaths = ['/login', '/setup']

function RootLayout() {
  const session = useSession()
  const navigate = useNavigate()
  const location = useLocation()

  // A session dropped mid-page (revoked, expired) sends the person to sign in
  // and brings them back here afterwards.
  useEffect(() => {
    if (!session && !publicPaths.includes(location.pathname)) {
      void navigate({ to: '/login', search: { redirect: location.href }, replace: true })
    }
  }, [session, location.pathname, location.href, navigate])

  const nav =
    'rounded-md px-2 py-1 text-sm text-stone-600 hover:bg-stone-100 dark:text-stone-300 dark:hover:bg-stone-800'
  const active = { className: `${nav} font-medium text-stone-900 dark:text-stone-100` }

  return (
    <div className="flex min-h-screen flex-col">
      <header className="border-b border-stone-200 dark:border-stone-800">
        <nav className="mx-auto flex max-w-6xl items-center gap-2 px-6 py-3">
          <Link to="/secrets" className="mr-4 flex items-center gap-2 font-semibold tracking-tight">
            <Ember />
            Hearthkey
          </Link>
          {session ? (
            <>
              <Link to="/secrets" className={nav} activeProps={active}>
                Secrets
              </Link>
              <Link to="/identities" className={nav} activeProps={active}>
                Identities
              </Link>
              <div className="ml-auto">
                <AccountMenu session={session} />
              </div>
            </>
          ) : null}
        </nav>
      </header>
      <main className="mx-auto w-full max-w-6xl flex-1 px-6 py-8">
        <Outlet />
      </main>
      <Devtools />
    </div>
  )
}
