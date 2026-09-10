import { lazy, Suspense } from 'react'
import { useRouter } from '@tanstack/react-router'
import { useQueryClient } from '@tanstack/react-query'
import { closeDevtoolsPanel, toggleDevtoolsPanel, useDevtoolsPanel } from '@/lib/devtools'

// The panels are stripped from production bundles, and nothing in the shell
// offers to open them there.
const RouterPanel = import.meta.env.PROD
  ? () => null
  : lazy(() =>
      import('@tanstack/react-router-devtools').then((m) => ({
        default: m.TanStackRouterDevtoolsPanel,
      })),
    )

const QueryPanel = import.meta.env.PROD
  ? () => null
  : lazy(() =>
      import('@tanstack/react-query-devtools').then((m) => ({
        default: m.ReactQueryDevtoolsPanel,
      })),
    )

/**
 * A drawer along the bottom of the shell holding the TanStack devtools,
 * opened from the Development group in the left navigation. It takes its own
 * room rather than floating over the page.
 */
export function DevtoolsDrawer({ floating = false }: { floating?: boolean }) {
  const panel = useDevtoolsPanel()
  const router = useRouter()
  const queryClient = useQueryClient()
  if (import.meta.env.PROD || !panel) return null
  const placement = floating ? 'fixed inset-x-0 bottom-0 z-30' : 'shrink-0'
  return (
    <div
      className={`${placement} h-[45vh] overflow-hidden border-t border-stone-300 dark:border-stone-700`}
    >
      <Suspense fallback={<div className="p-3 text-xs text-stone-500">Loading devtools…</div>}>
        {panel === 'router' ? (
          <RouterPanel
            router={router}
            isOpen
            setIsOpen={(open) => {
              if (!open) closeDevtoolsPanel()
            }}
            style={{ height: '100%' }}
          />
        ) : (
          <QueryPanel
            client={queryClient}
            onClose={closeDevtoolsPanel}
            style={{ height: '100%' }}
          />
        )}
      </Suspense>
    </div>
  )
}

/** The two devtools switches, as buttons for the nav or the floating pill. */
export function DevtoolsButtons({ className = '' }: { className?: string }) {
  const panel = useDevtoolsPanel()
  return (
    <>
      {(
        [
          ['router', 'Router devtools'],
          ['query', 'Query devtools'],
        ] as const
      ).map(([which, label]) => (
        <button
          key={which}
          type="button"
          onClick={() => toggleDevtoolsPanel(which)}
          aria-pressed={panel === which}
          className={`${className} ${panel === which ? 'bg-stone-200/70 font-medium text-stone-900 dark:bg-stone-800 dark:text-stone-100' : ''}`}
        >
          <ToolIcon />
          {label}
        </button>
      ))}
    </>
  )
}

/**
 * A small floating pill for screens outside the shell (setup, login), so the
 * devtools stay reachable there too. Dev builds only.
 */
export function DevPanel() {
  if (import.meta.env.PROD) return null
  return (
    <>
      <div className="fixed right-4 bottom-4 z-30 flex items-center gap-1 rounded-full border border-stone-300 bg-white p-1 shadow-lg dark:border-stone-700 dark:bg-stone-900">
        <span className="px-2 text-[11px] font-medium tracking-wide text-stone-500">Dev</span>
        <DevtoolsButtons className="inline-flex items-center gap-1.5 rounded-full px-2.5 py-1 text-xs text-stone-600 hover:bg-stone-100 dark:text-stone-300 dark:hover:bg-stone-800" />
      </div>
      <DevtoolsDrawer floating />
    </>
  )
}

export function ToolIcon() {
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
