// Paging (P2 §9): the shapes every list route's answer shares. `paging.ts`
// beside this folder reads them.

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
