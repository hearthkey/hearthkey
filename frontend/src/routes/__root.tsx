import { useEffect } from 'react'
import {
  Link,
  Outlet,
  createRootRouteWithContext,
  useLocation,
  useNavigate,
} from '@tanstack/react-router'
import type { QueryClient } from '@tanstack/react-query'
import { DevPanel, Ember, Shell } from '@/components/platform'
import { restoreSession } from '@/lib/guard'
import { useSession } from '@/lib/session'
import { m } from '@/paraglide/messages'

interface RouterContext {
  queryClient: QueryClient
}

export const Route = createRootRouteWithContext<RouterContext>()({
  // Settle a restored session before any page renders, so the header and
  // the guards agree on who is signed in.
  beforeLoad: () => restoreSession(),
  component: RootLayout,
  notFoundComponent: () => (
    <div className="p-8 text-accent">
      {m.root_not_found()}{' '}
      <Link to="/" className="text-primary underline">
        {m.root_not_found_link()}
      </Link>
    </div>
  ),
})

const publicPaths = ['/login', '/setup']

function RootLayout() {
  const session = useSession()
  const navigate = useNavigate()
  const location = useLocation()
  const isPublic = publicPaths.includes(location.pathname)

  // A session dropped mid-page (revoked, expired) sends the person to sign in
  // and brings them back here afterwards.
  useEffect(() => {
    if (!session && !isPublic) {
      void navigate({ to: '/login', search: { redirect: location.href }, replace: true })
    }
  }, [session, isPublic, location.href, navigate])

  if (session && !isPublic) {
    return (
      <Shell session={session}>
        <Outlet />
      </Shell>
    )
  }

  // Signed-out screens: a quiet page with only the mark.
  return (
    <div className="flex min-h-screen flex-col">
      <header className="px-6 py-4">
        <span className="flex items-center gap-2 font-semibold tracking-tight">
          <Ember />
          Hearthkey
        </span>
      </header>
      <main className="mx-auto w-full max-w-5xl flex-1 px-6 py-6">
        <Outlet />
      </main>
      <DevPanel />
    </div>
  )
}
