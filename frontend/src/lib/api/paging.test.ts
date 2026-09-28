import { afterEach, describe, expect, it, vi } from 'vitest';
import { fetchAll, pageQuery } from './paging';

describe('pageQuery', () => {
  it('sends only the filters that are set, a list once per value, then the page', () => {
    expect(
      pageQuery(
        { path: '/api', search: '', env: ['dev', 'prod'], status: null },
        { limit: 25, cursor: 'abc' },
      ),
    ).toBe('path=%2Fapi&env=dev&env=prod&limit=25&cursor=abc');
    expect(pageQuery({ search: '' }, { limit: 10, cursor: null })).toBe('limit=10');
  });
});

describe('fetchAll', () => {
  afterEach(() => vi.unstubAllGlobals());

  it('follows nextCursor to the end, a thousand rows a request', async () => {
    const fetch = vi.fn().mockImplementation((input: string) => {
      const cursor = new URL(input, 'http://ui').searchParams.get('cursor');
      return Promise.resolve(
        Response.json(
          cursor
            ? { users: [{ id: 'b' }], nextCursor: null, totalCount: 2 }
            : { users: [{ id: 'a' }], nextCursor: 'next', totalCount: 2 },
        ),
      );
    });
    vi.stubGlobal('fetch', fetch);
    await expect(fetchAll('/api/v1/users', 'users', { status: 'active' })).resolves.toEqual([
      { id: 'a' },
      { id: 'b' },
    ]);
    expect(fetch.mock.calls.map(([url]) => url)).toEqual([
      '/api/v1/users?status=active&limit=1000',
      '/api/v1/users?status=active&limit=1000&cursor=next',
    ]);
  });

  it('gives up and throws rather than follow nextCursor forever', async () => {
    // A server that never stops paging: every page comes back with another
    // cursor after it, forever.
    vi.stubGlobal(
      'fetch',
      vi.fn().mockImplementation((input: string) => {
        const cursor = new URL(input, 'http://ui').searchParams.get('cursor') ?? '0';
        const next = String(Number(cursor) + 1);
        return Promise.resolve(Response.json({ users: [], nextCursor: next, totalCount: 0 }));
      }),
    );
    await expect(fetchAll('/api/v1/users', 'users')).rejects.toThrow(/50 pages/);
  });
});
