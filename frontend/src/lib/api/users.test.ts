import { afterEach, describe, expect, it, vi } from 'vitest';
import { usersQueryOptions } from './index';

describe('usersQueryOptions', () => {
  afterEach(() => vi.unstubAllGlobals());

  it('gives up and throws rather than follow nextCursor forever', async () => {
    // A server that never stops paging: every page comes back non-empty with
    // another cursor after it, forever.
    vi.stubGlobal(
      'fetch',
      vi.fn().mockImplementation((input: string | URL) => {
        const cursor = new URL(input, 'http://ui').searchParams.get('cursor') ?? '0';
        const next = String(Number(cursor) + 1);
        return Promise.resolve(Response.json({ users: [], nextCursor: next }, { status: 200 }));
      }),
    );
    await expect(usersQueryOptions.queryFn!({} as never)).rejects.toThrow(/50 pages/);
  });
});
