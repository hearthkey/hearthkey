/**
 * The open code never imports the enterprise code. `src/ee/` imports
 * whatever it needs from the rest of `src/`; the reverse would put
 * proprietary code inside the open build's own modules. Two files are
 * allowed to: the route tree the router plugin generates from the one
 * registration (`src/routes/admin/(ee)/__virtual.ts`), and the gallery's
 * story list, which is never part of a release.
 */
import { describe, expect, it } from 'vitest';

// Every source file outside src/ee, as text, keyed by its path from here
// (`../lib/api/index.ts`). The generated messages are not code anyone writes.
const sources = import.meta.glob<string>(
  ['../**/*.{ts,tsx}', '!./**', '!../paraglide/**', '!../**/*.d.ts'],
  { query: '?raw', import: 'default', eager: true },
);

const allowed = new Set(['src/routeTree.gen.ts', 'src/stories/gallery/library.ts']);

/** `src/…` for a key of `sources`, or for any path resolved against one. */
function normalize(path: string): string {
  const out: string[] = [];
  for (const part of path.split('/')) {
    if (part === '..') out.pop();
    else if (part !== '.' && part !== '') out.push(part);
  }
  return out.join('/');
}

/** A key of `sources` (relative to src/ee) as a path from the repository root. */
const fromRoot = (key: string) => normalize(`src/ee/${key}`);

/** Every module a file names: static and dynamic imports, re-exports, and globs. */
function specifiers(text: string): string[] {
  const found: string[] = [];
  const patterns = [
    /\bfrom\s+['"]([^'"]+)['"]/g,
    /\bimport\s+['"]([^'"]+)['"]/g,
    /\bimport\(\s*['"]([^'"]+)['"]\s*\)/g,
  ];
  for (const pattern of patterns) {
    for (const match of text.matchAll(pattern)) found.push(match[1]!);
  }
  // A glob takes one pattern or a list of them; every one counts.
  for (const match of text.matchAll(
    /\bimport\.meta\.glob(?:<[^>]*>)?\(\s*(\[[^\]]*\]|'[^']*'|"[^"]*")/g,
  )) {
    for (const quoted of match[1]!.matchAll(/['"]!?([^'"]+)['"]/g)) found.push(quoted[1]!);
  }
  return found;
}

/** Where a specifier in `file` (a path from the root) lands, when it lands inside `src/`. */
function target(file: string, specifier: string): string | null {
  if (specifier.startsWith('@/')) return normalize(`src/${specifier.slice(2)}`);
  if (specifier.startsWith('.')) {
    return normalize(`${file.slice(0, file.lastIndexOf('/'))}/${specifier}`);
  }
  return null;
}

const inEe = (path: string | null) => path === 'src/ee' || !!path?.startsWith('src/ee/');

describe('the open code and src/ee', () => {
  it('reads the whole open tree', () => {
    const files = Object.keys(sources).map(fromRoot);
    expect(files).toContain('src/routes/__root.tsx');
    expect(files).toContain('src/lib/api/index.ts');
    expect(files.some((file) => inEe(file))).toBe(false);
  });

  it('imports nothing from src/ee outside the route registration', () => {
    const offending = Object.entries(sources)
      .map(([key, text]) => [fromRoot(key), text] as const)
      .filter(([file]) => !allowed.has(file))
      .flatMap(([file, text]) =>
        specifiers(text)
          .filter((specifier) => inEe(target(file, specifier)))
          .map((specifier) => `${file} → ${specifier}`),
      );
    expect(offending).toEqual([]);
  });

  it('notices an import into src/ee in every form it can take', () => {
    const file = 'src/routes/example.tsx';
    const lines = [
      "import { OrganizationsPage } from '@/ee/routes/organizations';",
      "export { licensed } from '../ee/license';",
      "const page = import('@/ee/pages');",
      "import '../ee/side-effect';",
      "const all = import.meta.glob<Story>(['./a/*.tsx', '../ee/stories/*.tsx']);",
    ];
    for (const line of lines) {
      const found = specifiers(line).map((specifier) => inEe(target(file, specifier)));
      expect(found, line).toContain(true);
    }
    expect(inEe(target(file, '@/lib/api'))).toBe(false);
    expect(inEe(target(file, '../eel/thing'))).toBe(false);
    expect(target(file, 'react')).toBeNull();
  });
});
