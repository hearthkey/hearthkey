import { useEffect } from 'react'
import {
  Link,
  Outlet,
  createRootRouteWithContext,
  useLocation,
  useNavigate,
} from '@tanstack/react-router'
import type { QueryClient } from '@tanstack/react-query'
import { Devtools } from '@/components/Devtools'
import { Shell } from '@/components/Shell'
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
        <Devtools />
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
      <Devtools />
    </div>
  )
}
