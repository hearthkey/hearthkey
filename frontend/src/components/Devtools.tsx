import { lazy, Suspense } from 'react'
import { useRouter } from '@tanstack/react-router'
import { useQueryClient } from '@tanstack/react-query'
import { closeDevtoolsPanel, useDevtoolsPanel } from '@/lib/devtools'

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
export function DevtoolsDrawer() {
  const panel = useDevtoolsPanel()
  const router = useRouter()
  const queryClient = useQueryClient()
  if (import.meta.env.PROD || !panel) return null
  return (
    <div className="h-[45vh] shrink-0 overflow-hidden border-t border-stone-300 dark:border-stone-700">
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
