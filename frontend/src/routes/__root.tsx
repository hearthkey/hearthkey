import { useEffect } from 'react'
import {
  Link,
  Outlet,
  createRootRouteWithContext,
  useLocation,
  useNavigate,
} from '@tanstack/react-router'
import type { QueryClient } from '@tanstack/react-query'
import { DevPanel, Ember, Shell, StepUpProvider } from '@/components/platform'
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

const publicPaths = ['/login', '/setup', '/forgot-password']

/**
 * The single-use-link pages: the bare path each one renders at, and the
 * `$token` path that redirects to it, which is the location for the moment
 * before that redirect lands.
 */
const publicLinkPaths = ['/invite', '/reset-password', '/account/email/confirm']

/**
 * Signed-out routes: no Shell, and a lost session never sends the visitor
 * away from one. A link in an email opens these regardless of who, if
 * anyone, is signed in on this browser.
 */
function isPublicPath(pathname: string): boolean {
  return (
    publicPaths.includes(pathname) ||
    publicLinkPaths.some((p) => pathname === p || pathname.startsWith(p + '/'))
  )
}

function RootLayout() {
  const session = useSession()
  const navigate = useNavigate()
  const location = useLocation()
  const isPublic = isPublicPath(location.pathname)

  // A session dropped mid-page (revoked, expired) sends the person to sign in
  // and brings them back here afterwards.
  useEffect(() => {
    if (!session && !isPublic) {
      void navigate({ to: '/login', search: { redirect: location.href }, replace: true })
    }
  }, [session, isPublic, location.href, navigate])

  // The step-up dialog (D06, M6.3) sits above every page: any mutation
  // anywhere that is refused with `step_up_required` raises this one dialog
  // and runs again by itself once the person has proved who they are.
  if (session && !isPublic) {
    return (
      <StepUpProvider>
        <Shell session={session}>
          <Outlet />
        </Shell>
      </StepUpProvider>
    )
  }

  // Signed-out screens: a quiet page with only the mark, and no step-up —
  // there is no session to step up, and a refusal there is a 401.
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
