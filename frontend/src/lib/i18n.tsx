import { Fragment } from 'react';
import type { ReactNode } from 'react';
import { getLocale } from '@/paraglide/runtime';

// Re-exported so every module reads the locale through one import; the file
// holds a component too, which is what react-refresh objects to.
// eslint-disable-next-line react-refresh/only-export-components
export { getLocale };

/** Renders the text between one pair of tags. */
export type TagRenderer = (inner: string) => ReactNode;

/**
 * A catalogue message that carries inline elements, written with named tags:
 * `"Group keys with slashes, as in <code>{example}</code>."`. Tags do not nest
 * and carry no attributes, which is all any sentence in the UI needs.
 *
 * Each span is handed to the matching renderer and wrapped in `<bdi>`, because
 * what sits inside a tag is data (a key, a URL, an id) and keeps its own
 * direction whichever way the sentence around it runs. A tag with no renderer
 * is rendered as plain text, tags and all, so a stale translation still reads.
 */
export function Rich({ text, tags }: { text: string; tags: Record<string, TagRenderer> }) {
  return <>{splitRich(text, tags)}</>;
}

const TAG = /<([A-Za-z][A-Za-z0-9_-]*)>([\s\S]*?)<\/\1>/g;

function splitRich(text: string, tags: Record<string, TagRenderer>): ReactNode[] {
  const out: ReactNode[] = [];
  let at = 0;
  for (const match of text.matchAll(TAG)) {
    const [whole, name, inner] = match;
    const render = tags[name];
    if (!render) continue; // an unknown tag stays part of the surrounding text
    if (match.index > at) out.push(text.slice(at, match.index));
    out.push(
      <Fragment key={match.index}>
        <bdi>{render(inner)}</bdi>
      </Fragment>,
    );
    at = match.index + whole.length;
  }
  if (at < text.length) out.push(text.slice(at));
  return out;
}
