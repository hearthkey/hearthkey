import { afterEach, describe, expect, it, vi } from 'vitest';
import { api, ApiError, login } from './api/index';
import { clearSession, getSession, setSession, userLabel } from './session';

const session = {
  expiresAt: '2026-09-10T00:00:00.000Z',
  user: {
    id: 'u1',
    email: 'admin@example.com',
    firstName: 'Ada',
    lastName: 'Lovelace',
    displayName: 'Ada Lovelace',
    instanceRole: 'admin' as const,
    photoUrl: null,
    locale: null,
    canCreateProjects: true,
  },
};

describe('session', () => {
  afterEach(() => {
    vi.unstubAllGlobals();
    clearSession();
  });

  it('labels a user by display name, else full name, else email', () => {
    expect(userLabel(session.user)).toBe('Ada Lovelace');
    expect(userLabel({ ...session.user, displayName: '' })).toBe('Ada Lovelace');
    expect(userLabel({ ...session.user, displayName: 'Countess' })).toBe('Countess');
    expect(userLabel({ ...session.user, displayName: '', firstName: '', lastName: '' })).toBe(
      'admin@example.com',
    );
  });

  it('lives in memory only', () => {
    const storage = { getItem: vi.fn(), setItem: vi.fn(), removeItem: vi.fn() };
    vi.stubGlobal('localStorage', storage);
    setSession(session);
    expect(getSession()).toEqual(session);
    clearSession();
    expect(getSession()).toBeNull();
    expect(storage.setItem).not.toHaveBeenCalled();
    expect(storage.getItem).not.toHaveBeenCalled();
  });

  it('lets the browser send the cookie and attaches no token', async () => {
    const fetchMock = vi.fn().mockResolvedValue(Response.json({ ok: true }));
    vi.stubGlobal('fetch', fetchMock);
    setSession(session);
    await api('/api/v1/auth/me');
    const init = fetchMock.mock.calls[0][1] as RequestInit;
    expect(init.credentials).toBe('same-origin');
    expect('Authorization' in (init.headers as Record<string, string>)).toBe(false);
  });

  it('asks for the session as a cookie on sign-in', async () => {
    const fetchMock = vi.fn().mockResolvedValue(Response.json(session));
    vi.stubGlobal('fetch', fetchMock);
    await expect(login({ email: 'a@b', password: 'pw' })).resolves.toEqual(session);
    const init = fetchMock.mock.calls[0][1] as RequestInit;
    expect(JSON.parse(init.body as string)).toEqual({ email: 'a@b', password: 'pw', cookie: true });
  });

  it('signs out when the server no longer honours the session', async () => {
    vi.stubGlobal(
      'fetch',
      vi
        .fn()
        .mockResolvedValue(
          Response.json({ error: { code: 'unauthorized', message: 'expired' } }, { status: 401 }),
        ),
    );
    setSession(session);
    await expect(api('/api/v1/auth/me')).rejects.toBeInstanceOf(ApiError);
    expect(getSession()).toBeNull();
  });

  it('keeps the session on a failed sign-in attempt', async () => {
    vi.stubGlobal(
      'fetch',
      vi
        .fn()
        .mockResolvedValue(
          Response.json({ error: { code: 'invalid_credentials' } }, { status: 401 }),
        ),
    );
    setSession(session);
    await expect(api('/api/v1/auth/login', { method: 'POST' })).rejects.toBeInstanceOf(ApiError);
    expect(getSession()).toEqual(session);
  });
});
