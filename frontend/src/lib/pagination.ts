import { useState } from 'react';

/**
 * Tables page in the browser. Every list here arrives whole (the overview is
 * never paged and `/admin/users` follows its cursor to the end), is filtered
 * client-side, and is then cut into pages: paging is how many rows are drawn,
 * never what is fetched.
 */
export const pageSize = 25;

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
export function pageOf<T>(items: T[], page: number, size = pageSize): Page<T> {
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
 * not the URL, like the filters it follows.
 */
export function usePagination<T>(items: T[], resetKey: string, size = pageSize) {
  const [state, setState] = useState({ page: 1, key: resetKey });
  // Reset while rendering rather than in an effect, so no frame shows page 3
  // of a list that has just been narrowed to one page.
  if (state.key !== resetKey) setState({ page: 1, key: resetKey });
  const current = pageOf(items, state.key === resetKey ? state.page : 1, size);
  return {
    ...current,
    onPageChange: (page: number) => setState({ page, key: resetKey }),
  };
}
