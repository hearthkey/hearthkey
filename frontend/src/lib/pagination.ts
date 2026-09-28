import { useDeferredValue, useEffect, useState, useSyncExternalStore } from 'react';
import { useSuspenseQuery } from '@tanstack/react-query';
import type { QueryKey, UseSuspenseQueryOptions } from '@tanstack/react-query';
import type { PageAt, PageInfo } from './api/paging';

/**
 * Tables page on the server (P2 §9): each page is one request for `limit`
 * rows from a cursor, with the table's filters sent along, so a filter is
 * honest about rows on pages not fetched yet. The table holds the cursors of
 * the pages it has visited, so Previous goes back without a cursor of its own.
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
  /** One-based. */
  page: number;
  pageCount: number;
  total: number;
  /** One-based positions of the first and last row on this page. */
  first: number;
  last: number;
  onPageChange: (page: number) => void;
  pageSize: number;
  pageSizes: readonly number[];
  onPageSizeChange: (size: number) => void;
}

/** Where a table is: the cursors of the pages visited so far, and which one is showing. */
export interface PagingState {
  /** What the pages were fetched under: the filters and the page size. */
  key: string;
  /** `cursors[i]` starts page `i + 1`; the first is always null. */
  cursors: (string | null)[];
  index: number;
}

export const firstPage = (key: string): PagingState => ({ key, cursors: [null], index: 0 });

/**
 * The control's numbers for one page, from where it sits, the page size and
 * what the server said: the rows before it are the full pages visited, and
 * there is a next page exactly when the server gave a cursor for one.
 */
export function pageControl(
  state: PagingState,
  size: number,
  info: PageInfo,
  rows: number,
): Omit<PaginationControl, 'onPageChange' | 'onPageSizeChange' | 'pageSizes'> {
  const page = state.index + 1;
  const before = state.index * size;
  return {
    page,
    pageCount: info.nextCursor ? page + 1 : page,
    total: info.totalCount,
    first: rows === 0 ? 0 : before + 1,
    last: before + rows,
    pageSize: size,
  };
}

/** The state after moving one page on, to the page `nextCursor` starts. */
export function nextPage(state: PagingState, nextCursor: string): PagingState {
  return {
    ...state,
    cursors: [...state.cursors.slice(0, state.index + 1), nextCursor],
    index: state.index + 1,
  };
}

/** The state after moving one page back, which keeps the cursor it came from. */
export const previousPage = (state: PagingState): PagingState => ({
  ...state,
  index: Math.max(0, state.index - 1),
});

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
 * What a search field sends: the text trimmed, once it has stopped changing
 * for `ms` (so every keystroke is not a request of its own), and nothing at
 * once when the field is cleared.
 */
export function useSearchText(raw: string, ms = 250): string {
  const text = raw.trim();
  const [settled, setSettled] = useState(text);
  useEffect(() => {
    const timer = setTimeout(() => setSettled(text), ms);
    return () => clearTimeout(timer);
  }, [text, ms]);
  return text === '' ? '' : settled;
}

/**
 * One page of a table, fetched on the server. `filters` is whatever narrows
 * the list (the search text, a status, a role, the folder): when it or the
 * page size changes, paging starts again at the first page without a cursor,
 * since a cursor is only good with the filters it came from. `options` makes
 * the page's query from the filters and where the page starts; `rowsOf` says
 * how many rows an answer holds.
 *
 * Moving to another page, or narrowing the list, keeps the page on screen
 * until the next one has arrived (a deferred value, so the suspense fallback
 * never flashes); `isStale` says one is on its way. A page a delete has
 * emptied, past the first, steps back to the one before it. The page lives in
 * component state, not the URL, like the filters it follows.
 */
export function usePagination<F extends object, T extends PageInfo, K extends QueryKey>(
  filters: F,
  options: (params: F & PageAt) => UseSuspenseQueryOptions<T, Error, T, K>,
  rowsOf: (data: T) => number,
) {
  const size = usePageSize();
  const key = JSON.stringify([filters, size]);
  const [state, setState] = useState(() => firstPage(key));
  // Reset while rendering rather than in an effect, so no frame asks for page 3
  // of a list that has just been narrowed to one page.
  let current = state;
  if (state.key !== key) {
    current = firstPage(key);
    setState(current);
  }
  const wanted = useStable({ filters, size, state: current });
  const shown = useDeferredValue(wanted);
  const params = {
    ...shown.filters,
    limit: shown.size,
    cursor: shown.state.cursors[shown.state.index] ?? null,
  };
  const { data } = useSuspenseQuery(options(params));
  const rows = rowsOf(data);
  const isStale = shown !== wanted;

  // A delete took the last rows of a page past the first: show the one before.
  if (!isStale && rows === 0 && current.index > 0) setState(previousPage(current));

  const pagination: PaginationControl = {
    ...pageControl(shown.state, shown.size, data, rows),
    pageSizes,
    onPageChange: (page: number) => {
      if (page === shown.state.index + 2 && data.nextCursor) {
        setState(nextPage(shown.state, data.nextCursor));
      } else if (page === shown.state.index) {
        setState(previousPage(shown.state));
      }
    },
    onPageSizeChange: (next: number) => {
      if (isPageSize(next)) setStoredPageSize(next);
    },
  };
  return { data, params, isStale, pagination };
}
