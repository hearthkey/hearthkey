import type { ComponentType } from 'react';

/** What a story file may export beside its default component. */
export type StoryMeta = { name?: string; description?: string };

type StoryModule = { default: ComponentType; story?: StoryMeta };

// A story is a file: src/stories/<order>-<group>/<order>-<name>.tsx, or the
// same under src/ee/stories for the enterprise components. The gallery's own
// files carry no numeric prefix, so the pattern never sees them. The
// gallery is never built into a release, so listing the enterprise stories
// here puts nothing proprietary into the open build.
const modules = import.meta.glob<StoryModule>(
  ['../[0-9]*-*/[0-9]*-*.tsx', '../../ee/stories/[0-9]*-*/[0-9]*-*.tsx'],
  { eager: true },
);

export type Story = {
  /** `group/name`, the hash route. */
  id: string;
  group: string;
  name: string;
  description?: string;
  Component: ComponentType;
  path: string;
};

export type Group = { id: string; name: string; stories: Story[] };

function parse(segment: string): { order: number; slug: string } {
  const m = /^(\d+)-(.+)$/.exec(segment);
  return m
    ? { order: Number(m[1]), slug: m[2]! }
    : { order: Number.MAX_SAFE_INTEGER, slug: segment };
}

function titleCase(slug: string): string {
  return slug.replace(/-/g, ' ').replace(/^./, (c) => c.toUpperCase());
}

function build(): Group[] {
  const groups = new Map<string, { order: number; group: Group; orders: Map<string, number> }>();
  for (const [path, mod] of Object.entries(modules)) {
    const [dir, file] = path.split('/').slice(-2) as [string, string];
    const g = parse(dir);
    const s = parse(file.replace(/\.tsx$/, ''));
    let entry = groups.get(g.slug);
    if (!entry) {
      entry = {
        order: g.order,
        group: { id: g.slug, name: titleCase(g.slug), stories: [] },
        orders: new Map(),
      };
      groups.set(g.slug, entry);
    }
    entry.orders.set(s.slug, s.order);
    entry.group.stories.push({
      id: `${g.slug}/${s.slug}`,
      group: entry.group.name,
      name: mod.story?.name ?? titleCase(s.slug),
      description: mod.story?.description,
      Component: mod.default,
      path: path.startsWith('../../ee/')
        ? `src/ee/stories/${dir}/${file}`
        : `src/stories/${dir}/${file}`,
    });
  }
  const list = [...groups.values()].sort(
    (a, b) => a.order - b.order || a.group.id.localeCompare(b.group.id),
  );
  for (const { group, orders } of list) {
    group.stories.sort((a, b) => {
      const ao = orders.get(a.id.split('/')[1]!)!;
      const bo = orders.get(b.id.split('/')[1]!)!;
      return ao - bo || a.name.localeCompare(b.name);
    });
  }
  return list.map((l) => l.group);
}

export const groups: Group[] = build();

export const stories: Story[] = groups.flatMap((g) => g.stories);

/** The story a hash like `#/buttons/button` names, or the first one. */
export function storyFor(hash: string): Story | undefined {
  const id = hash.replace(/^#\/?/, '').replace(/\/$/, '');
  return stories.find((s) => s.id === id) ?? stories[0];
}
