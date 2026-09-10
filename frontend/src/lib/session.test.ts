import { afterEach, describe, expect, it, vi } from 'vitest'
import { api, ApiError } from './api'
import { clearSession, getSession, setSession } from './session'

const session = {
  token: 'tok-1',
  expiresAt: '2026-09-10T00:00:00.000Z',
  user: { id: 'u1', email: 'admin@example.com', displayName: 'Admin' },
}

describe('session', () => {
  afterEach(() => {
    vi.unstubAllGlobals()
    clearSession()
  })

  it('attaches the bearer token to requests', async () => {
    const fetchMock = vi.fn().mockResolvedValue(Response.json({ ok: true }))
    vi.stubGlobal('fetch', fetchMock)
    setSession(session)
    await api('/api/v1/auth/me')
    const init = fetchMock.mock.calls[0][1] as RequestInit
    expect((init.headers as Record<string, string>).Authorization).toBe('Bearer tok-1')
  })

  it('clears the session when the server rejects the token', async () => {
    vi.stubGlobal(
      'fetch',
      vi
        .fn()
        .mockResolvedValue(
          Response.json({ error: { code: 'unauthorized', message: 'expired' } }, { status: 401 }),
        ),
    )
    setSession(session)
    await expect(api('/api/v1/auth/me')).rejects.toBeInstanceOf(ApiError)
    expect(getSession()).toBeNull()
  })

  it('keeps the session on a 401 from an unauthenticated call', async () => {
    vi.stubGlobal(
      'fetch',
      vi
        .fn()
        .mockResolvedValue(
          Response.json({ error: { code: 'invalid_credentials' } }, { status: 401 }),
        ),
    )
    setSession(session)
    await expect(
      api('/api/v1/auth/login', { headers: { Authorization: '' } }),
    ).rejects.toBeInstanceOf(ApiError)
    expect(getSession()).toEqual(session)
  })
})
