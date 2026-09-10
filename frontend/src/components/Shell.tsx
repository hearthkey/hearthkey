import { Fragment, useState, type ReactNode } from 'react'
import { Link } from '@tanstack/react-router'
import { useQuery } from '@tanstack/react-query'
import { statusQueryOptions } from '@/lib/api'
import { toggleDevtoolsPanel, useDevtoolsPanel } from '@/lib/devtools'
import { useHeaderState } from '@/lib/header'
import type { Session } from '@/lib/session'
import { AccountMenu } from './AccountMenu'
import { DevtoolsDrawer } from './Devtools'
import { Ember } from './ui'

/**
 * The application frame: a top bar with the path and the account, a left
 * navigation rail, and a content area that scrolls by itself.
 */
export function Shell({ session, children }: { session: Session; children: ReactNode }) {
  const [navOpen, setNavOpen] = useState(false)
  return (
    <div className="flex h-screen flex-col overflow-hidden bg-stone-50 dark:bg-stone-950">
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
    <header className="flex h-12 shrink-0 items-center gap-3 border-b border-stone-200 bg-white px-3 dark:border-stone-800 dark:bg-stone-900">
      <button
        type="button"
        onClick={onToggleNav}
        aria-label="Toggle navigation"
        className="rounded-md p-1.5 text-stone-600 hover:bg-stone-100 md:hidden dark:text-stone-300 dark:hover:bg-stone-800"
      >
        <svg width="18" height="18" viewBox="0 0 18 18" fill="none" aria-hidden="true">
          <path
            d="M2 4.5h14M2 9h14M2 13.5h14"
            stroke="currentColor"
            strokeWidth="1.5"
            strokeLinecap="round"
          />
        </svg>
      </button>
      <Link
        to="/secrets"
        className="flex items-center gap-2 pr-2 font-semibold tracking-tight"
        aria-label="Hearthkey home"
      >
        <Ember />
        <span className="hidden sm:inline">Hearthkey</span>
      </Link>
      <nav aria-label="Path" className="flex min-w-0 items-center text-sm">
        {crumbs.map((c, i) => (
          <Fragment key={i}>
            <span aria-hidden="true" className="px-1.5 text-stone-300 dark:text-stone-600">
              /
            </span>
            {c.onSelect ? (
              <button
                type="button"
                onClick={c.onSelect}
                className="truncate rounded px-1 py-0.5 text-stone-600 hover:bg-stone-100 hover:text-stone-900 dark:text-stone-300 dark:hover:bg-stone-800 dark:hover:text-stone-100"
              >
                {c.label}
              </button>
            ) : (
              <span
                className={`truncate px-1 ${i === crumbs.length - 1 ? 'font-medium text-stone-900 dark:text-stone-100' : 'text-stone-600 dark:text-stone-300'}`}
              >
                {c.label}
              </span>
            )}
          </Fragment>
        ))}
      </nav>
      <div className="ml-auto flex items-center gap-2">
        {actions}
        <AccountMenu session={session} />
      </div>
    </header>
  )
}

const items = [
  { to: '/secrets', label: 'Secrets', icon: KeyIcon },
  { to: '/identities', label: 'Identities', icon: IdentityIcon },
] as const

function Sidebar({ open, onClose }: { open: boolean; onClose: () => void }) {
  const status = useQuery(statusQueryOptions)
  const devPanel = useDevtoolsPanel()
  const item =
    'flex items-center gap-2.5 rounded-md px-2.5 py-1.5 text-[14px] text-stone-600 hover:bg-stone-200/60 hover:text-stone-900 dark:text-stone-300 dark:hover:bg-stone-800 dark:hover:text-stone-100'
  const active = {
    className: `${item} bg-stone-200/70 font-medium text-stone-900 dark:bg-stone-800 dark:text-stone-100`,
  }
  return (
    <>
      {open ? (
        <div
          className="fixed inset-0 z-10 bg-stone-900/30 md:hidden"
          onClick={onClose}
          aria-hidden="true"
        />
      ) : null}
      <aside
        className={`fixed inset-y-0 left-0 z-20 mt-12 flex w-56 shrink-0 flex-col border-r border-stone-200 bg-stone-100 transition-transform md:static md:mt-0 md:translate-x-0 dark:border-stone-800 dark:bg-stone-900 ${open ? 'translate-x-0' : '-translate-x-full'}`}
      >
        <nav aria-label="Sections" className="flex-1 space-y-0.5 p-3">
          {items.map(({ to, label, icon: Icon }) => (
            <Link key={to} to={to} className={item} activeProps={active} onClick={onClose}>
              <Icon />
              {label}
            </Link>
          ))}
        </nav>
        {import.meta.env.DEV ? (
          <div className="border-t border-stone-200 p-3 dark:border-stone-800">
            <div className="px-2.5 pb-1 text-[11px] font-medium tracking-wide text-stone-500">
              Development
            </div>
            {(
              [
                ['router', 'Router devtools'],
                ['query', 'Query devtools'],
              ] as const
            ).map(([panel, label]) => (
              <button
                key={panel}
                type="button"
                onClick={() => toggleDevtoolsPanel(panel)}
                aria-pressed={devPanel === panel}
                className={devPanel === panel ? active.className : `${item} w-full`}
              >
                <ToolIcon />
                {label}
              </button>
            ))}
          </div>
        ) : null}
        <div className="border-t border-stone-200 px-4 py-3 text-xs text-stone-500 dark:border-stone-800">
          {status.data ? (
            <span className="inline-flex items-center gap-2">
              <span
                className={`inline-block size-1.5 rounded-full ${status.data.database === 'ok' ? 'bg-emerald-500' : 'bg-red-500'}`}
              />
              server {status.data.version}
            </span>
          ) : (
            <span className="inline-flex items-center gap-2">
              <span className="inline-block size-1.5 rounded-full bg-stone-400" />
              server unreachable
            </span>
          )}
        </div>
      </aside>
    </>
  )
}

function ToolIcon() {
  return (
    <svg
      width="16"
      height="16"
      viewBox="0 0 16 16"
      fill="none"
      aria-hidden="true"
      className="shrink-0"
    >
      <path
        d="M10.5 2.5a3 3 0 0 0-2.9 3.8L3 10.9V13h2.1l4.6-4.6a3 3 0 0 0 3.8-3.7l-1.8 1.8-1.6-.4-.4-1.6 1.8-1.8Z"
        stroke="currentColor"
        strokeWidth="1.4"
        strokeLinejoin="round"
      />
    </svg>
  )
}

function KeyIcon() {
  return (
    <svg
      width="16"
      height="16"
      viewBox="0 0 16 16"
      fill="none"
      aria-hidden="true"
      className="shrink-0"
    >
      <circle cx="5.5" cy="10.5" r="3" stroke="currentColor" strokeWidth="1.5" />
      <path
        d="M7.8 8.2 13.5 2.5M11 5l2 2M9.5 6.5l2 2"
        stroke="currentColor"
        strokeWidth="1.5"
        strokeLinecap="round"
      />
    </svg>
  )
}

function IdentityIcon() {
  return (
    <svg
      width="16"
      height="16"
      viewBox="0 0 16 16"
      fill="none"
      aria-hidden="true"
      className="shrink-0"
    >
      <rect x="2" y="3" width="12" height="10" rx="2" stroke="currentColor" strokeWidth="1.5" />
      <circle cx="6" cy="7.5" r="1.5" stroke="currentColor" strokeWidth="1.5" />
      <path
        d="M4 11c.5-1 1.2-1.5 2-1.5s1.5.5 2 1.5M9.5 6.5H12M9.5 9H12"
        stroke="currentColor"
        strokeWidth="1.5"
        strokeLinecap="round"
      />
    </svg>
  )
}
