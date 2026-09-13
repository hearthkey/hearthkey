import { Fragment, useState, type ReactNode } from 'react'
import { Link } from '@tanstack/react-router'
import { useQuery } from '@tanstack/react-query'
import { cva } from 'class-variance-authority'
import { IdCardIcon, KeyRoundIcon, MenuIcon } from 'lucide-react'
import {
  Breadcrumb,
  BreadcrumbItem,
  BreadcrumbLink,
  BreadcrumbList,
  BreadcrumbPage,
  BreadcrumbSeparator,
  IconButton,
} from '@/components/primitive'
import { Ember } from '../Ember'
import { cn } from '@/lib/cn'
import { statusQueryOptions } from '@/lib/api'
import { useHeaderState } from '@/lib/header'
import type { Session } from '@/lib/session'
import { m } from '@/paraglide/messages'
import { AccountMenu } from '../AccountMenu'
import { DevtoolsButtons, DevtoolsDrawer, StoriesLink } from '../Devtools'

/**
 * The application frame: a top bar with the path and the account, a left
 * navigation rail, and a content area that scrolls by itself.
 */
export function Shell({ session, children }: { session: Session; children: ReactNode }) {
  const [navOpen, setNavOpen] = useState(false)
  return (
    <div className="flex h-screen flex-col overflow-hidden bg-page">
      <TopBar session={session} onToggleNav={() => setNavOpen((o) => !o)} />
      <div className="flex min-h-0 flex-1">
        <Sidebar open={navOpen} onClose={() => setNavOpen(false)} />
        <main className="min-w-0 flex-1 overflow-x-hidden overflow-y-auto">
          <div className="mx-auto w-full max-w-8xl px-4 py-5 sm:px-6 lg:px-8">{children}</div>
        </main>
      </div>
      <DevtoolsDrawer />
    </div>
  )
}

function TopBar({ session, onToggleNav }: { session: Session; onToggleNav: () => void }) {
  const { crumbs, actions } = useHeaderState()
  return (
    <header className="flex h-12 shrink-0 items-center gap-3 border-b border-border bg-container px-3">
      <IconButton
        variant="ghost-muted"
        size="sm"
        aria-label={m.shell_toggle_navigation()}
        onClick={onToggleNav}
        className="md:hidden"
      >
        <MenuIcon />
      </IconButton>
      <Link
        to="/secrets"
        className="flex items-center gap-2 pe-2 font-semibold tracking-tight"
        aria-label={m.shell_home()}
      >
        <Ember />
        <span className="hidden sm:inline">Hearthkey</span>
      </Link>
      <Breadcrumb className="min-w-0">
        <BreadcrumbList>
          {crumbs.map((c, i) => (
            <Fragment key={i}>
              <BreadcrumbSeparator />
              <BreadcrumbItem>
                {c.onSelect ? (
                  <BreadcrumbLink onClick={c.onSelect}>{c.label}</BreadcrumbLink>
                ) : i === crumbs.length - 1 ? (
                  <BreadcrumbPage>{c.label}</BreadcrumbPage>
                ) : (
                  <span className="truncate px-1">{c.label}</span>
                )}
              </BreadcrumbItem>
            </Fragment>
          ))}
        </BreadcrumbList>
      </Breadcrumb>
      <div className="ms-auto flex items-center gap-2">
        {actions}
        <AccountMenu session={session} />
      </div>
    </header>
  )
}

const navItemVariants = cva(
  'flex w-full items-center gap-2.5 rounded-md px-2.5 py-1.5 text-[14px] text-label transition-colors outline-0 hover:bg-foreground/5 hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring/50 [&>svg]:size-4 [&>svg]:shrink-0 [&>svg]:text-accent',
  {
    variants: {
      isActive: { true: 'bg-foreground/5 font-medium text-foreground [&>svg]:text-foreground' },
    },
  },
)

const items = [
  { to: '/secrets', label: m.shell_nav_secrets, icon: KeyRoundIcon },
  { to: '/identities', label: m.shell_nav_identities, icon: IdCardIcon },
] as const

function Sidebar({ open, onClose }: { open: boolean; onClose: () => void }) {
  const status = useQuery(statusQueryOptions)
  return (
    <>
      {open ? (
        <div
          className="fixed inset-0 z-10 bg-black/30 md:hidden"
          onClick={onClose}
          aria-hidden="true"
        />
      ) : null}
      <aside
        className={cn(
          'fixed inset-y-0 start-0 z-20 mt-12 flex w-56 shrink-0 flex-col border-e border-border bg-container transition-transform md:static md:mt-0 md:translate-x-0 md:rtl:translate-x-0',
          // The slide is a transform, which has no logical form: the closed
          // position is off the start edge, whichever edge that is.
          open ? 'translate-x-0' : '-translate-x-full rtl:translate-x-full',
        )}
      >
        <nav aria-label={m.shell_sections()} className="flex-1 space-y-0.5 p-3">
          {items.map(({ to, label, icon: Icon }) => (
            <Link
              key={to}
              to={to}
              className={navItemVariants()}
              activeProps={{ className: navItemVariants({ isActive: true }) }}
              onClick={onClose}
            >
              <Icon />
              {label()}
            </Link>
          ))}
        </nav>
        {import.meta.env.DEV ? (
          <div className="border-t border-border p-3">
            <div className="px-2.5 pb-1 text-[11px] font-medium tracking-wide text-accent">
              {m.shell_development()}
            </div>
            <DevtoolsButtons
              className={navItemVariants()}
              activeClassName={navItemVariants({ isActive: true })}
            />
            <StoriesLink className={navItemVariants()} />
          </div>
        ) : null}
        <div className="border-t border-border px-4 py-3 text-xs text-accent">
          {status.data ? (
            <span className="inline-flex items-center gap-2">
              <span
                className={cn(
                  'inline-block size-1.5 rounded-full',
                  status.data.database === 'ok' ? 'bg-success' : 'bg-danger',
                )}
              />
              {m.shell_server_version({ version: status.data.version })}
            </span>
          ) : (
            <span className="inline-flex items-center gap-2">
              <span className="inline-block size-1.5 rounded-full bg-muted" />
              {m.shell_server_unreachable()}
            </span>
          )}
        </div>
      </aside>
    </>
  )
}
