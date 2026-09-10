import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { api, ApiError } from './api'
import { clearSession, getSession, setSession } from './session'

const session = {
  token: 'tok-1',
  expiresAt: '2026-09-10T00:00:00.000Z',
  user: { id: 'u1', email: 'admin@example.com', displayName: 'Admin' },
}

// A minimal localStorage for the node test environment.
function fakeStorage() {
  const items = new Map<string, string>()
  return {
    getItem: (k: string) => items.get(k) ?? null,
    setItem: (k: string, v: string) => void items.set(k, v),
    removeItem: (k: string) => void items.delete(k),
    items,
  }
}

describe('session', () => {
  const storage = fakeStorage()
  beforeEach(() => vi.stubGlobal('localStorage', storage))
  afterEach(() => {
    vi.unstubAllGlobals()
    clearSession()
  })

  it('persists to localStorage and clears it on sign-out', () => {
    setSession(session)
    expect(JSON.parse(storage.items.get('hearthkey.session') ?? 'null')).toEqual(session)
    clearSession()
    expect(storage.items.has('hearthkey.session')).toBe(false)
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
    expect(storage.items.has('hearthkey.session')).toBe(false)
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
