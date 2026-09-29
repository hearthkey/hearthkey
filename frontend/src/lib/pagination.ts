import { useDeferredValue, useEffect, useEffectEvent, useState, useSyncExternalStore } from 'react';
import { redirect } from '@tanstack/react-router';
import type { ParsedLocation } from '@tanstack/react-router';
import { useSuspenseQuery } from '@tanstack/react-query';
import type { QueryKey, UseSuspenseQueryOptions } from '@tanstack/react-query';
import { ApiError } from './api/client';
import type { PageAt, PageInfo } from './api/paging';

/**
 * Tables page on the server (P2 §9): each page is one request for `limit`
 * rows from a cursor, with the table's filters sent along, so a filter is
 * honest about rows on pages not fetched yet. A table's state is its route's
 * address (P2 §9, "The web UI's addresses"): `cursor` names the page (absent
 * on the first), `search` the search text and each filter its query name, and
 * the answer's `offset` and `prevCursor` give the range shown and the way
 * back, so a reload or a link lands on the same rows.
 */
export const pageSizes = [10, 25, 50] as const;
export type PageSize = (typeof pageSizes)[number];
export const defaultPageSize: PageSize = 50;

/**
 * Rows per page is one choice for every table, remembered per browser under
 * `hearthkey.pageSize` in `localStorage`: a convenience like the last project
 * opened, which costs nothing when storage is blocked (the choice then lasts
 * until the page is reloaded).
 */
const storageKey = 'hearthkey.pageSize';
const listeners = new Set<() => void>();
let unstored: PageSize | null = null;

function isPageSize(n: number): n is PageSize {
  return (pageSizes as readonly number[]).includes(n);
}

export function storedPageSize(): PageSize {
  try {
    const n = Number(localStorage.getItem(storageKey));
    if (isPageSize(n)) return n;
  } catch {
    // A private window or blocked site data: fall through.
  }
  return unstored ?? defaultPageSize;
}

export function setStoredPageSize(size: PageSize) {
  unstored = size;
  try {
    localStorage.setItem(storageKey, String(size));
  } catch {
    // As above: remembering is optional.
  }
  for (const listener of listeners) listener();
}

function subscribe(listener: () => void) {
  listeners.add(listener);
  // Another tab choosing a size changes this one's tables too.
  const onStorage = (e: StorageEvent) => {
    if (e.key === storageKey) listener();
  };
  window.addEventListener('storage', onStorage);
  return () => {
    listeners.delete(listener);
    window.removeEventListener('storage', onStorage);
  };
}

/** The rows-per-page choice, re-rendering when any table changes it. */
export function usePageSize(): PageSize {
  return useSyncExternalStore(subscribe, storedPageSize, () => defaultPageSize);
}

/** What the `Pagination` control under a table is drawn from. */
export interface PaginationControl {
  total: number;
  /** One-based positions of the first and last row on this page. */
  first: number;
  last: number;
  hasPrevious: boolean;
  hasNext: boolean;
  onPrevious: () => void;
  onNext: () => void;
  pageSize: number;
  pageSizes: readonly number[];
  onPageSizeChange: (size: number) => void;
}

/**
 * The control's numbers for one answer: the range is the server's `offset`
 * and the rows it holds, there is a page before when it gave a `prevCursor`
 * and one after when it gave a `nextCursor`.
 */
export function pageControl(
  size: number,
  info: PageInfo,
  rows: number,
): Pick<PaginationControl, 'total' | 'first' | 'last' | 'hasPrevious' | 'hasNext' | 'pageSize'> {
  return {
    total: info.totalCount,
    first: rows === 0 ? 0 : info.offset + 1,
    last: info.offset + rows,
    hasPrevious: info.prevCursor !== null,
    hasNext: info.nextCursor !== null,
    pageSize: size,
  };
}

/**
 * A text parameter of an address: a non-empty string, trimmed, or nothing.
 * The router reads a value that looks like JSON as JSON, so a number or a
 * boolean typed into the address is read back as the text it was.
 */
export function textParam(raw: unknown): string | undefined {
  const value = typeof raw === 'number' || typeof raw === 'boolean' ? String(raw) : raw;
  if (typeof value !== 'string') return undefined;
  const trimmed = value.trim();
  return trimmed === '' ? undefined : trimmed;
}

/** A cursor as the address carries it: opaque, so any non-empty string, untouched. */
export const cursorParam = (raw: unknown): string | undefined =>
  typeof raw === 'string' && raw !== '' ? raw : undefined;

/** What every paged table keeps in its address: which page, and the search text. */
export interface PagedSearch {
  cursor?: string;
  search?: string;
}

/** The `cursor` and `search` of an address, anything malformed dropped. */
export const pagedSearch = (raw: Record<string, unknown>): PagedSearch => ({
  cursor: cursorParam(raw.cursor),
  search: textParam(raw.search),
});

/** Whether a failure is the server refusing a cursor (malformed, or from other filters). */
export const isCursorInvalid = (error: unknown) =>
  error instanceof ApiError && error.code === 'cursor_invalid';

/** The address `location` names, without its `cursor`. */
function withoutCursor(location: ParsedLocation): string {
  const url = new URL(location.href, 'http://address.invalid');
  url.searchParams.delete('cursor');
  return url.pathname + url.search + url.hash;
}

/**
 * A loader's read of the page the address names. A cursor the server refuses
 * (from a stale link, other filters, or typed by hand) is not an error screen:
 * the address drops it, replacing the entry, and the first page shows.
 */
export async function ensurePage<T>(
  load: Promise<T>,
  location: ParsedLocation,
  cursor: string | undefined,
): Promise<T> {
  try {
    return await load;
  } catch (error) {
    if (cursor && isCursorInvalid(error)) {
      throw redirect({ href: withoutCursor(location), replace: true });
    }
    throw error;
  }
}

/** A value that stays the same object while its JSON does, so it can be a dependency. */
function useStable<T>(value: T): T {
  const [held, setHeld] = useState(value);
  if (JSON.stringify(held) !== JSON.stringify(value)) {
    setHeld(value);
    return value;
  }
  return held;
}

/**
 * A search box over an address's `search`. The box is the person's own text,
 * seeded from the address; what the address holds drives the query. What is
 * typed reaches the address once it has stopped changing for `ms` (so every
 * keystroke is not a navigation of its own), trimmed, and at once when the
 * box is cleared; `settle` makes that navigation. While the address catches
 * up, the box keeps what is being typed; when the address changes on its own
 * (Back, Forward, a link), the box follows it. `scope` is what the text
 * belongs to (the folder, the group): in another one the box starts again
 * from the address, and nothing typed in the last one follows it there.
 */
export function useSearchBox(
  value: string | undefined,
  settle: (text: string | undefined) => void,
  { scope = '', ms = 250 }: { scope?: string; ms?: number } = {},
): [string, (text: string) => void] {
  const current = value ?? '';
  const [box, setBox] = useState(current);
  const [seen, setSeen] = useState({ value: current, scope });
  // What this box has sent and the address has not shown yet, oldest first:
  // an address that arrives at one of them is the box's own doing.
  const [sent, setSent] = useState<string[]>([]);
  if (seen.scope !== scope) {
    setSeen({ value: current, scope });
    setSent([]);
    setBox(current);
  } else if (seen.value !== current) {
    setSeen({ value: current, scope });
    const ours = sent.indexOf(current);
    if (ours >= 0) setSent(sent.slice(ours + 1));
    else {
      setSent([]);
      setBox(current);
    }
  }
  const text = box.trim();
  // The last text sent, or the address when nothing is on its way.
  const target = sent.length > 0 ? sent[sent.length - 1] : current;
  const send = (next: string) => {
    setSent((list) => [...list, next]);
    settle(next === '' ? undefined : next);
  };
  const onSettle = useEffectEvent(send);
  useEffect(() => {
    if (text === target || text === '') return;
    const timer = setTimeout(() => onSettle(text), ms);
    return () => clearTimeout(timer);
  }, [text, target, ms]);
  // Clearing the box clears the address at once.
  const change = (next: string) => {
    setBox(next);
    if (next.trim() === '' && target !== '') send('');
  };
  return [box, change];
}

/** Where a table's address says it is, and how to move it to another page. */
export interface TableAddress<F> {
  /** What narrows the list, as the address holds it. */
  filters: F;
  /** The page, absent for the first. */
  cursor: string | undefined;
  /**
   * Moves to the page `cursor` starts (none for the first), pushing a history
   * entry, or replacing the one showing when `replace` is set.
   */
  setCursor: (cursor: string | undefined, replace: boolean) => void;
}

/**
 * One page of a table, fetched on the server, at the page its address names.
 * `filters` is whatever narrows the list (the search text, a status, a role,
 * the folder), read from the address; changing one is the route's own
 * navigation, which replaces the entry and drops the cursor, since a cursor is
 * only good with the filters it came from. `options` makes the page's query
 * from the filters and where the page starts; `rowsOf` says how many rows an
 * answer holds.
 *
 * Next pushes an entry with the answer's `nextCursor`, Previous one with its
 * `prevCursor`; an answer at `offset` 0 that came from a cursor drops it from
 * the address (replacing), so a first page's address stays clean. Changing
 * the page size drops the cursor the same way. A page a delete has emptied,
 * past the first, replaces its entry with the page before it. Moving keeps the
 * page on screen until the next one has arrived (a deferred value, so the
 * suspense fallback never flashes); `isStale` says one is on its way.
 */
export function usePagination<F extends object, T extends PageInfo, K extends QueryKey>(
  address: TableAddress<F>,
  options: (params: F & PageAt) => UseSuspenseQueryOptions<T, Error, T, K>,
  rowsOf: (data: T) => number,
) {
  const size = usePageSize();
  const { filters, cursor, setCursor } = address;
  const wanted = useStable({ filters, size, cursor: cursor ?? null });
  const shown = useDeferredValue(wanted);
  const params = { ...shown.filters, limit: shown.size, cursor: shown.cursor };
  const { data } = useSuspenseQuery(options(params));
  const rows = rowsOf(data);
  const isStale = shown !== wanted;

  const move = useEffectEvent(setCursor);
  const settledCursor = isStale ? null : shown.cursor;
  // A delete took the last rows of a page past the first: show the one before.
  const emptied = !isStale && rows === 0 && data.offset > 0;
  const back = data.prevCursor;
  const atStart = !isStale && data.offset === 0;
  useEffect(() => {
    if (settledCursor === null) return;
    if (emptied) move(back ?? undefined, true);
    else if (atStart) move(undefined, true);
  }, [settledCursor, emptied, back, atStart]);

  const pagination: PaginationControl = {
    ...pageControl(shown.size, data, rows),
    pageSizes,
    onNext: () => {
      if (data.nextCursor) setCursor(data.nextCursor, false);
    },
    onPrevious: () => {
      if (data.prevCursor) setCursor(data.prevCursor, false);
    },
    onPageSizeChange: (next: number) => {
      if (!isPageSize(next)) return;
      setStoredPageSize(next);
      if (cursor) setCursor(undefined, true);
    },
  };
  return { data, params, isStale, pagination };
}
