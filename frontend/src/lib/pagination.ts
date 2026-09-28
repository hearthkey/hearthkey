import { useState, useSyncExternalStore } from 'react';

/**
 * Tables page in the browser. Every list here arrives whole (the overview is
 * never paged and `/admin/users` follows its cursor to the end), is filtered
 * client-side, and is then cut into pages: paging is how many rows are drawn,
 * never what is fetched.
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

/** A list's slice for one page, and what the `Pagination` control shows. */
export interface Page<T> {
  items: T[];
  page: number;
  pageCount: number;
  total: number;
  /** One-based positions of the first and last row on this page. */
  first: number;
  last: number;
}

/**
 * The slice of `items` on `page`, one-based. A page past the end is the last
 * page, so a list that shrank under it (a delete, a narrower filter) still
 * shows rows rather than nothing.
 */
export function pageOf<T>(items: T[], page: number, size: number = defaultPageSize): Page<T> {
  const total = items.length;
  const pageCount = Math.max(1, Math.ceil(total / size));
  const current = Math.min(Math.max(1, Math.floor(page)), pageCount);
  const start = (current - 1) * size;
  const end = Math.min(start + size, total);
  return {
    items: items.slice(start, end),
    page: current,
    pageCount,
    total,
    first: total === 0 ? 0 : start + 1,
    last: end,
  };
}

/**
 * Pages over a list the caller has already filtered. `resetKey` is whatever
 * narrows the list (the search text, a filter, the folder): when it changes,
 * paging starts again at the first page. The page lives in component state,
 * not the URL, like the filters it follows; the page size is the one stored
 * choice every table shares.
 */
export function usePagination<T>(items: T[], resetKey: string) {
  const size = usePageSize();
  const [state, setState] = useState({ page: 1, key: resetKey });
  // Reset while rendering rather than in an effect, so no frame shows page 3
  // of a list that has just been narrowed to one page.
  if (state.key !== resetKey) setState({ page: 1, key: resetKey });
  const current = pageOf(items, state.key === resetKey ? state.page : 1, size);
  return {
    ...current,
    pageSize: size,
    pageSizes,
    onPageChange: (page: number) => setState({ page, key: resetKey }),
    // Keep the first row on screen in view: it lands on whichever page of the
    // new size holds it.
    onPageSizeChange: (next: number) => {
      if (!isPageSize(next)) return;
      setState({ page: current.first > 0 ? Math.ceil(current.first / next) : 1, key: resetKey });
      setStoredPageSize(next);
    },
  };
}
