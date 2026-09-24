import { lazy, Suspense } from 'react';
import { useRouter } from '@tanstack/react-router';
import { useQueryClient } from '@tanstack/react-query';
import { BookOpenIcon, WrenchIcon } from 'lucide-react';
import { cn } from '@/lib/cn';
import { closeDevtoolsPanel, toggleDevtoolsPanel, useDevtoolsPanel } from '@/lib/devtools';

// The panels are stripped from production bundles, and nothing in the shell
// offers to open them there.
const RouterPanel = import.meta.env.PROD
  ? () => null
  : lazy(() =>
      import('@tanstack/react-router-devtools').then((m) => ({
        default: m.TanStackRouterDevtoolsPanel,
      })),
    );

const QueryPanel = import.meta.env.PROD
  ? () => null
  : lazy(() =>
      import('@tanstack/react-query-devtools').then((m) => ({
        default: m.ReactQueryDevtoolsPanel,
      })),
    );

/**
 * A drawer along the bottom of the shell holding the TanStack devtools,
 * opened from the Development group in the left navigation. It takes its own
 * room rather than floating over the page.
 */
export function DevtoolsDrawer({ floating = false }: { floating?: boolean }) {
  const panel = useDevtoolsPanel();
  const router = useRouter();
  const queryClient = useQueryClient();
  if (import.meta.env.PROD || !panel) return null;
  return (
    <div
      className={cn(
        'h-[45vh] overflow-hidden border-t border-border',
        floating ? 'fixed inset-x-0 bottom-0 z-30' : 'shrink-0',
      )}
    >
      <Suspense
        fallback={
          <div className="p-3 text-xs text-accent">
            {
              // eslint-disable-next-line react/jsx-no-literals -- dev-only chrome: stripped from production builds, never translated
              'Loading devtools…'
            }
          </div>
        }
      >
        {panel === 'router' ? (
          <RouterPanel
            router={router}
            isOpen
            setIsOpen={(open) => {
              if (!open) closeDevtoolsPanel();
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
  );
}

/** The two devtools switches, as buttons for the nav or the floating pill. */
export function DevtoolsButtons({
  className,
  activeClassName,
}: {
  className: string;
  activeClassName: string;
}) {
  const panel = useDevtoolsPanel();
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
          className={panel === which ? activeClassName : className}
        >
          <WrenchIcon />
          {label}
        </button>
      ))}
    </>
  );
}

/** Opens the component gallery (`/stories/`, served by the dev server) in a new tab. */
export function StoriesLink({ className }: { className: string }) {
  return (
    <a href="/stories/" target="_blank" rel="noreferrer" className={className}>
      <BookOpenIcon />
      {
        // eslint-disable-next-line react/jsx-no-literals -- dev-only chrome: stripped from production builds, never translated
        'Stories'
      }
    </a>
  );
}

/**
 * A small floating pill for screens outside the shell (setup, login), so the
 * devtools stay reachable there too. Dev builds only.
 */
export function DevPanel() {
  if (import.meta.env.PROD) return null;
  const pill =
    'inline-flex items-center gap-1.5 rounded-full px-2.5 py-1 text-xs text-label hover:bg-foreground/5 hover:text-foreground [&>svg]:size-3.5';
  return (
    <>
      <div className="fixed end-4 bottom-4 z-30 flex items-center gap-1 rounded-full border border-border bg-popover p-1 shadow-lg">
        <span className="px-2 text-[11px] font-medium tracking-wide text-accent">
          {
            // eslint-disable-next-line react/jsx-no-literals -- dev-only chrome: stripped from production builds, never translated
            'Dev'
          }
        </span>
        <DevtoolsButtons
          className={pill}
          activeClassName={cn(pill, 'bg-foreground/5 font-medium text-foreground')}
        />
        <StoriesLink className={pill} />
      </div>
      <DevtoolsDrawer floating />
    </>
  );
}
