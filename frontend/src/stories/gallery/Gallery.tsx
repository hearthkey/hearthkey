import { useEffect, useState, useSyncExternalStore } from 'react';
import type { ReactNode } from 'react';
import { cn } from '@/lib/cn';
import type { Direction } from '@/lib/direction';
import { Ember } from '@/components/platform';
import { getLocale, locales, setLocale } from '@/paraglide/runtime';
import type { Locale } from '@/paraglide/runtime';
import { groups, storyFor } from './library';
import type { Story } from './library';

const localeLabels: Record<Locale, string> = { en: 'en', 'en-XA': 'en-XA' };

const widths = {
  sm: { label: 'Phone', maxWidth: '24rem' },
  md: { label: 'Panel', maxWidth: '42rem' },
  full: { label: 'Full', maxWidth: 'none' },
} as const;

type Width = keyof typeof widths;

const directions = [
  { value: 'ltr', label: 'LTR' },
  { value: 'rtl', label: 'RTL' },
] as const satisfies readonly { value: Direction; label: string }[];

/** Remembers one preference in the top bar. A forgotten one is fine. */
function stored(key: string): string | null {
  try {
    return localStorage.getItem(`hearthkey.stories.${key}`);
  } catch {
    return null;
  }
}

function remember(key: string, value: string) {
  try {
    localStorage.setItem(`hearthkey.stories.${key}`, value);
  } catch {
    // A forgotten preference is fine.
  }
}

/**
 * The gallery's reading direction, remembered like the width, and the other
 * half of the pair Base UI needs: `<DirectionProvider>` in `main.tsx` takes
 * the value, and the document takes the `dir` attribute the CSS reads.
 *
 * It goes on `<html>` rather than on the preview alone because Sheet, Dialog
 * and the menus render through a portal on `<body>`, where nothing inside the
 * preview container would reach them.
 */
export function useStoriesDirection() {
  const [direction, setDirection] = useState<Direction>(() =>
    stored('direction') === 'rtl' ? 'rtl' : 'ltr',
  );
  useEffect(() => {
    document.documentElement.dir = direction;
  }, [direction]);
  function pick(next: Direction) {
    setDirection(next);
    remember('direction', next);
  }
  return [direction, pick] as const;
}

function subscribe(cb: () => void) {
  window.addEventListener('hashchange', cb);
  return () => window.removeEventListener('hashchange', cb);
}

function useCurrentStory(): Story | undefined {
  const hash = useSyncExternalStore(
    subscribe,
    () => window.location.hash,
    () => '',
  );
  return storyFor(hash);
}

/**
 * Looking at a component under the pseudolocale is how expansion and script
 * differences get caught, so the switch sits next to the width one. Paraglide
 * reloads the document by default; the gallery keeps its state in the hash and
 * in localStorage, so a reload costs nothing if `reload: false` is refused.
 */
function LocaleSwitch() {
  const [current, setCurrent] = useState<Locale>(() => getLocale());
  function pick(locale: Locale) {
    setCurrent(locale);
    try {
      void setLocale(locale, { reload: false });
    } catch {
      void setLocale(locale);
    }
  }
  return (
    <Segmented
      label="Locale"
      options={locales.map((l) => ({ value: l, label: localeLabels[l] }))}
      value={current}
      onChange={pick}
    />
  );
}

const navItem =
  'flex w-full items-center gap-2 rounded-md px-2.5 py-1 text-[14px] text-label transition-colors outline-0 hover:bg-foreground/5 hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring/50';
const navItemActive = 'bg-foreground/5 font-medium text-foreground';

/** One option from a small set, for the switches in the top bar. */
function Segmented<T extends string>({
  label,
  options,
  value,
  onChange,
  className,
}: {
  label: string;
  options: readonly { value: T; label: string }[];
  value: T;
  onChange: (value: T) => void;
  className?: string;
}) {
  return (
    <div
      role="group"
      aria-label={label}
      className={cn(
        'flex items-center gap-1 rounded-md border border-border p-0.5 text-xs',
        className,
      )}
    >
      {options.map((o) => (
        <button
          key={o.value}
          type="button"
          onClick={() => onChange(o.value)}
          aria-pressed={value === o.value}
          className={cn(
            'rounded px-2 py-0.5 text-label outline-0 hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring/50',
            value === o.value && 'bg-foreground/5 font-medium text-foreground',
          )}
        >
          {o.label}
        </button>
      ))}
    </div>
  );
}

/**
 * The gallery: every story file, grouped, with the chosen one rendered at
 * the width and in the reading direction picked in the top bar. Nothing here
 * talks to the server.
 */
export function Gallery({
  direction,
  onDirectionChange,
}: {
  direction: Direction;
  onDirectionChange: (direction: Direction) => void;
}) {
  const story = useCurrentStory();
  const [width, setWidth] = useState<Width>(() => {
    const w = stored('width');
    return w && w in widths ? (w as Width) : 'full';
  });

  useEffect(() => {
    document.title = story ? `${story.name} · Hearthkey stories` : 'Hearthkey stories';
  }, [story]);

  function pickWidth(w: Width) {
    setWidth(w);
    remember('width', w);
  }

  const widthOptions = (Object.keys(widths) as Width[]).map((w) => ({
    value: w,
    label: widths[w].label,
  }));

  return (
    <div className="flex h-screen flex-col overflow-hidden bg-page">
      <header className="flex h-12 shrink-0 items-center gap-3 border-b border-border bg-container px-4">
        <a href="#/" className="flex items-center gap-2 font-semibold tracking-tight">
          <Ember />
          Hearthkey
        </a>
        <span className="text-sm text-accent">stories</span>
        <Segmented
          label="Frame width"
          className="ms-auto"
          options={widthOptions}
          value={width}
          onChange={pickWidth}
        />
        <Segmented
          label="Reading direction"
          options={directions}
          value={direction}
          onChange={onDirectionChange}
        />
        <LocaleSwitch />
      </header>
      <div className="flex min-h-0 flex-1">
        <aside className="w-56 shrink-0 overflow-y-auto border-e border-border bg-container p-3">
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
              <StoryPage story={story} maxWidth={widths[width].maxWidth} direction={direction} />
            ) : (
              <p className="text-accent">
                No stories yet. Add a file under <code>src/stories/1-group/1-name.tsx</code>.
              </p>
            )}
          </div>
        </main>
      </div>
    </div>
  );
}

function StoryPage({
  story,
  maxWidth,
  direction,
}: {
  story: Story;
  maxWidth: string;
  direction: Direction;
}) {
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
      <Frame maxWidth={maxWidth} direction={direction}>
        <story.Component />
      </Frame>
    </article>
  );
}

function Frame({
  maxWidth,
  direction,
  children,
}: {
  maxWidth: string;
  direction: Direction;
  children: ReactNode;
}) {
  return (
    <div
      data-slot="story-frame"
      dir={direction}
      className={cn(
        'space-y-8',
        maxWidth !== 'none' && 'rounded-xl border border-dashed border-border p-4',
      )}
      style={{ maxWidth }}
    >
      {children}
    </div>
  );
}
