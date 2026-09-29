import { describe, expect, it } from 'vitest';
import {
  cursorParam,
  pageControl,
  pageSizes,
  pagedSearch,
  setStoredPageSize,
  storedPageSize,
  textParam,
} from './pagination';

describe('server paging', () => {
  it('draws the range from the answer’s offset and its rows', () => {
    expect(
      pageControl(10, { offset: 20, nextCursor: 'n', prevCursor: 'p', totalCount: 42 }, 10),
    ).toEqual({ total: 42, first: 21, last: 30, hasPrevious: true, hasNext: true, pageSize: 10 });
    // The last page: no cursor after it, so no page after it.
    expect(
      pageControl(10, { offset: 20, nextCursor: null, prevCursor: 'p', totalCount: 22 }, 2),
    ).toMatchObject({ first: 21, last: 22, hasNext: false, hasPrevious: true });
  });

  it('has one empty page for an empty list', () => {
    expect(
      pageControl(50, { offset: 0, nextCursor: null, prevCursor: null, totalCount: 0 }, 0),
    ).toEqual({ total: 0, first: 0, last: 0, hasPrevious: false, hasNext: false, pageSize: 50 });
  });
});

describe('a table’s address', () => {
  it('keeps a cursor as it is and trims the search text, dropping what is malformed', () => {
    expect(pagedSearch({ cursor: 'abc=', search: '  db ' })).toEqual({
      cursor: 'abc=',
      search: 'db',
    });
    expect(pagedSearch({ cursor: 3, search: '   ' })).toEqual({
      cursor: undefined,
      search: undefined,
    });
    expect(cursorParam(['a'])).toBeUndefined();
    // The router reads `?search=42` as a number: it is still the text typed.
    expect(textParam(42)).toBe('42');
    expect(textParam({ a: 1 })).toBeUndefined();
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
