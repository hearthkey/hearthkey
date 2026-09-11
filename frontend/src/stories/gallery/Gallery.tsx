import { useEffect, useState, useSyncExternalStore, type ReactNode } from 'react'
import { cn } from '@/lib/cn'
import { Ember } from '@/components/platform'
import { groups, storyFor, type Story } from './library'

const widths = {
  sm: { label: 'Phone', maxWidth: '24rem' },
  md: { label: 'Panel', maxWidth: '42rem' },
  full: { label: 'Full', maxWidth: 'none' },
} as const

type Width = keyof typeof widths

function subscribe(cb: () => void) {
  window.addEventListener('hashchange', cb)
  return () => window.removeEventListener('hashchange', cb)
}

function useCurrentStory(): Story | undefined {
  const hash = useSyncExternalStore(
    subscribe,
    () => window.location.hash,
    () => '',
  )
  return storyFor(hash)
}

const navItem =
  'flex w-full items-center gap-2 rounded-md px-2.5 py-1 text-[14px] text-label transition-colors outline-0 hover:bg-foreground/5 hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring/50'
const navItemActive = 'bg-foreground/5 font-medium text-foreground'

/**
 * The gallery: every story file, grouped, with the chosen one rendered at
 * the width picked in the top bar. Nothing here talks to the server.
 */
export function Gallery() {
  const story = useCurrentStory()
  const [width, setWidth] = useState<Width>(() => {
    try {
      const w = localStorage.getItem('hearthkey.stories.width')
      return w && w in widths ? (w as Width) : 'full'
    } catch {
      return 'full'
    }
  })

  useEffect(() => {
    document.title = story ? `${story.name} · Hearthkey stories` : 'Hearthkey stories'
  }, [story])

  function pickWidth(w: Width) {
    setWidth(w)
    try {
      localStorage.setItem('hearthkey.stories.width', w)
    } catch {
      // A forgotten preference is fine.
    }
  }

  return (
    <div className="flex h-screen flex-col overflow-hidden bg-page">
      <header className="flex h-12 shrink-0 items-center gap-3 border-b border-border bg-container px-4">
        <a href="#/" className="flex items-center gap-2 font-semibold tracking-tight">
          <Ember />
          Hearthkey
        </a>
        <span className="text-sm text-accent">stories</span>
        <div className="ml-auto flex items-center gap-1 rounded-md border border-border p-0.5 text-xs">
          {(Object.keys(widths) as Width[]).map((w) => (
            <button
              key={w}
              type="button"
              onClick={() => pickWidth(w)}
              aria-pressed={width === w}
              className={cn(
                'rounded px-2 py-0.5 text-label outline-0 hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring/50',
                width === w && 'bg-foreground/5 font-medium text-foreground',
              )}
            >
              {widths[w].label}
            </button>
          ))}
        </div>
      </header>
      <div className="flex min-h-0 flex-1">
        <aside className="w-56 shrink-0 overflow-y-auto border-r border-border bg-container p-3">
          <nav aria-label="Stories" className="space-y-4">
            {groups.map((g) => (
              <div key={g.id}>
                <div className="px-2.5 pb-1 text-[11px] font-medium tracking-wide text-accent">
                  {g.name}
                </div>
                <div className="space-y-0.5">
                  {g.stories.map((s) => (
                    <a
                      key={s.id}
                      href={`#/${s.id}`}
                      aria-current={story?.id === s.id ? 'page' : undefined}
                      className={cn(navItem, story?.id === s.id && navItemActive)}
                    >
                      {s.name}
                    </a>
                  ))}
                </div>
              </div>
            ))}
          </nav>
        </aside>
        <main className="min-w-0 flex-1 overflow-x-hidden overflow-y-auto">
          <div className="mx-auto w-full max-w-8xl px-6 py-6 lg:px-8">
            {story ? (
              <StoryPage story={story} maxWidth={widths[width].maxWidth} />
            ) : (
              <p className="text-accent">
                No stories yet. Add a file under <code>src/stories/1-group/1-name.tsx</code>.
              </p>
            )}
          </div>
        </main>
      </div>
    </div>
  )
}

function StoryPage({ story, maxWidth }: { story: Story; maxWidth: string }) {
  return (
    <article className="space-y-6">
      <header className="space-y-1">
        <div className="text-xs text-accent">{story.group}</div>
        <h1 className="text-xl font-semibold tracking-tight">{story.name}</h1>
        {story.description ? (
          <p className="max-w-3xl text-[15px] leading-relaxed text-accent">{story.description}</p>
        ) : null}
        <p className="font-mono text-xs text-muted">{story.path}</p>
      </header>
      <Frame maxWidth={maxWidth}>
        <story.Component />
      </Frame>
    </article>
  )
}

function Frame({ maxWidth, children }: { maxWidth: string; children: ReactNode }) {
  return (
    <div
      data-slot="story-frame"
      className={cn(
        'space-y-8',
        maxWidth !== 'none' && 'rounded-xl border border-dashed border-border p-4',
      )}
      style={{ maxWidth }}
    >
      {children}
    </div>
  )
}
