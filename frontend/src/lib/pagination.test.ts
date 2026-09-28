import { describe, expect, it } from 'vitest';
import {
  firstPage,
  nextPage,
  pageControl,
  pageSizes,
  previousPage,
  setStoredPageSize,
  storedPageSize,
} from './pagination';

describe('server paging', () => {
  it('starts at the first page with no cursor', () => {
    expect(firstPage('k')).toEqual({ key: 'k', cursors: [null], index: 0 });
  });

  it('keeps the cursors it visited, so Previous needs none of its own', () => {
    const second = nextPage(firstPage('k'), 'c2');
    const third = nextPage(second, 'c3');
    expect(third).toMatchObject({ cursors: [null, 'c2', 'c3'], index: 2 });
    const back = previousPage(third);
    expect(back).toMatchObject({ cursors: [null, 'c2', 'c3'], index: 1 });
    // Going on again from there replaces what lay beyond with the fresh cursor.
    expect(nextPage(back, 'c3b')).toMatchObject({ cursors: [null, 'c2', 'c3b'], index: 2 });
    expect(previousPage(firstPage('k')).index).toBe(0);
  });

  it('counts the rows from the index, the page size and the server total', () => {
    const third = nextPage(nextPage(firstPage('k'), 'a'), 'b');
    expect(pageControl(third, 10, { nextCursor: 'c', totalCount: 42 }, 10)).toEqual({
      page: 3,
      pageCount: 4,
      total: 42,
      first: 21,
      last: 30,
      pageSize: 10,
    });
    // The last page: no cursor after it, so no page after it.
    expect(pageControl(third, 10, { nextCursor: null, totalCount: 22 }, 2)).toMatchObject({
      pageCount: 3,
      first: 21,
      last: 22,
    });
  });

  it('has one empty page for an empty list', () => {
    expect(pageControl(firstPage('k'), 50, { nextCursor: null, totalCount: 0 }, 0)).toEqual({
      page: 1,
      pageCount: 1,
      total: 0,
      first: 0,
      last: 0,
      pageSize: 50,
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
