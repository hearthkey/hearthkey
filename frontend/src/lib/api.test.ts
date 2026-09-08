import { afterEach, describe, expect, it, vi } from 'vitest'
import { api, ApiError } from './api'

describe('api', () => {
  afterEach(() => vi.unstubAllGlobals())

  it('parses JSON on success', async () => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(Response.json({ ok: true })))
    await expect(api<{ ok: boolean }>('/api/v1/x')).resolves.toEqual({ ok: true })
  })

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
    )
    const err = await api('/api/v1/x').catch((e: unknown) => e)
    expect(err).toBeInstanceOf(ApiError)
    expect(err).toMatchObject({ status: 404, code: 'not_found', message: 'no such route' })
  })
})
