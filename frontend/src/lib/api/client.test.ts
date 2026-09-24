import { afterEach, describe, expect, it, vi } from 'vitest';
import { api, ApiError, describeError, describedCodes } from './index';
import { errorCodes } from '../errorCodes';

describe('api', () => {
  afterEach(() => vi.unstubAllGlobals());

  it('parses JSON on success', async () => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(Response.json({ ok: true })));
    await expect(api<{ ok: boolean }>('/api/v1/x')).resolves.toEqual({ ok: true });
  });

  it('throws ApiError with the server envelope', async () => {
    vi.stubGlobal(
      'fetch',
      vi
        .fn()
        .mockResolvedValue(
          Response.json(
            { error: { code: 'not_found', message: 'no such route' } },
            { status: 404 },
          ),
        ),
    );
    const err = await api('/api/v1/x').catch((e: unknown) => e);
    expect(err).toBeInstanceOf(ApiError);
    expect(err).toMatchObject({ status: 404, code: 'not_found', message: 'no such route' });
  });

  it('carries the envelope params, and defaults them to empty', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn().mockResolvedValue(
        Response.json(
          {
            error: {
              code: 'key_too_long',
              message: 'key must be at most 256 characters',
              params: { max: 256 },
            },
          },
          { status: 400 },
        ),
      ),
    );
    const err = (await api('/api/v1/x').catch((e: unknown) => e)) as ApiError;
    expect(err.params).toEqual({ max: 256 });
    expect(new ApiError(500, 'internal_error', 'x').params).toEqual({});
  });
});

describe('describeError', () => {
  it('words every code the backend can return', () => {
    expect([...describedCodes()].sort()).toEqual([...errorCodes].sort());
  });

  it('puts the server params into the sentence', () => {
    expect(describeError(new ApiError(400, 'key_too_long', 'x', { max: 256 }))).toBe(
      'Keys are at most 256 characters.',
    );
    expect(describeError(new ApiError(429, 'rate_limited', 'x', { retryAfter: 43 }))).toBe(
      'Too many attempts. Try again in 43 seconds.',
    );
    expect(describeError(new ApiError(503, 'unavailable', 'x', { reason: 'database' }))).toBe(
      'The server is temporarily unavailable (database). Try again shortly.',
    );
  });

  it('never returns the server text itself', () => {
    const secret = 'the server said something in English';
    expect(describeError(new ApiError(418, 'brand_new_code', secret))).toBe(
      'Something went wrong (brand_new_code).',
    );
    expect(describeError(new TypeError(secret))).toBe('The server could not be reached.');
    expect(describeError(new Error(secret))).toBe('Something went wrong.');
    expect(describeError(secret)).toBe('Something went wrong.');
  });
});
