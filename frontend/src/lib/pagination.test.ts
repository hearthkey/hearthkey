import { describe, expect, it } from 'vitest';
import { pageOf, pageSizes, setStoredPageSize, storedPageSize } from './pagination';

const rows = (n: number) => Array.from({ length: n }, (_, i) => i + 1);

describe('pageOf', () => {
  it('cuts a list into pages of the given size', () => {
    const p = pageOf(rows(12), 2, 5);
    expect(p.items).toEqual([6, 7, 8, 9, 10]);
    expect(p).toMatchObject({ page: 2, pageCount: 3, total: 12, first: 6, last: 10 });
  });

  it('gives the last page what is left', () => {
    expect(pageOf(rows(12), 3, 5)).toMatchObject({ items: [11, 12], first: 11, last: 12 });
  });

  it('shows the last page when asked for one past the end', () => {
    expect(pageOf(rows(7), 4, 5)).toMatchObject({ page: 2, items: [6, 7] });
    expect(pageOf(rows(7), 0, 5)).toMatchObject({ page: 1, items: [1, 2, 3, 4, 5] });
  });

  it('has one empty page for an empty list', () => {
    expect(pageOf([], 1, 5)).toEqual({
      items: [],
      page: 1,
      pageCount: 1,
      total: 0,
      first: 0,
      last: 0,
    });
  });
});

describe('the stored page size', () => {
  it('is fifty until one is chosen, and only ever one of the offered sizes', () => {
    // No localStorage in this environment: the choice lives in memory.
    expect(storedPageSize()).toBe(50);
    setStoredPageSize(10);
    expect(storedPageSize()).toBe(10);
    expect(pageSizes).toEqual([10, 25, 50]);
  });
});
