import { api } from './client';

// Paging (P2 §9). Every list route answers one page at a time: `limit` rows
// (default 100, at most 1000) from an opaque `cursor`, with the `nextCursor`
// to ask for next (null on the last page) and the `totalCount` of rows the
// same query holds across every page. A cursor is good only with the filters
// it was issued under, so a table that changes a filter starts again without.

/** Where one page starts, and how many rows it holds. */
export interface PageAt {
  limit: number;
  /** Null for the first page. */
  cursor: string | null;
}

/** What every paged answer carries beside its rows. */
export interface PageInfo {
  nextCursor: string | null;
  totalCount: number;
  /** How many matching rows come before this page's first: 0 on the first page. */
  offset: number;
  /** The page that ends just before this one, at the same limit; null on the first page. */
  prevCursor: string | null;
}

/** One page of a list, whatever the route calls its rows. */
export interface Page<T> extends PageInfo {
  items: T[];
}

/** The most rows the server hands back in one page. */
export const maxLimit = 1000;

/**
 * A list route's query string: the filters that are set (an empty string or
 * an empty list is no filter at all, as the server reads it too), a list
 * repeated once per value, then `limit` and `cursor`.
 */
export function pageQuery(
  filters: Record<string, string | string[] | null | undefined>,
  at?: Partial<PageAt>,
): string {
  const q = new URLSearchParams();
  for (const [name, value] of Object.entries(filters)) {
    if (Array.isArray(value)) for (const v of value) q.append(name, v);
    else if (value) q.set(name, value);
  }
  if (at?.limit) q.set('limit', String(at.limit));
  if (at?.cursor) q.set('cursor', at.cursor);
  return q.toString();
}

/** A path with its query string, or without one when there is nothing to ask. */
export const withQuery = (path: string, query: string) => (query ? `${path}?${query}` : path);

/** One page of the list at `path`, its rows under `plural` in the answer. */
export async function fetchPage<T>(
  path: string,
  plural: string,
  filters: Record<string, string | string[] | null | undefined>,
  at: PageAt,
): Promise<Page<T>> {
  const r = await api<Record<string, unknown> & PageInfo>(withQuery(path, pageQuery(filters, at)));
  return {
    items: (r[plural] as T[] | undefined) ?? [],
    nextCursor: r.nextCursor ?? null,
    totalCount: r.totalCount ?? 0,
    offset: r.offset ?? 0,
    prevCursor: r.prevCursor ?? null,
  };
}

/**
 * Past any real instance, so a server that never stops paging fails loudly
 * instead of looping forever: fifty pages of a thousand rows.
 */
export const maxPages = 50;

/**
 * Every page of the list at `path`, for the places that need it whole (the
 * project switcher, a picker in a dialog, the check a page makes across every
 * row): follows `nextCursor` to the end, a thousand rows a request, rather
 * than stopping silently at the server's default page.
 */
export async function fetchAll<T>(
  path: string,
  plural: string,
  filters: Record<string, string | string[] | null | undefined> = {},
): Promise<T[]> {
  const rows: T[] = [];
  let cursor: string | null = null;
  for (let page = 0; page < maxPages; page++) {
    const r: Page<T> = await fetchPage<T>(path, plural, filters, { limit: maxLimit, cursor });
    rows.push(...r.items);
    cursor = r.nextCursor;
    if (!cursor) return rows;
  }
  throw new Error(`the list at ${path} did not end after ${maxPages} pages`);
}
