// @vitest-environment jsdom
import { describe, expect, it } from 'vitest'
import { screen, waitFor } from '@testing-library/react'
import { fakeApi, renderApp } from '@/test/harness'

describe('route guard', () => {
  it('sends a signed-out visitor to sign in and remembers where they were going', async () => {
    const api = fakeApi()
    const app = renderApp(api, '/secrets')
    await screen.findByRole('heading', { name: 'Sign in' })
    expect(app.location().pathname).toBe('/login')
    expect(app.location().search).toEqual({ redirect: '/secrets' })
    // One question to the server about the session, and nothing about secrets.
    expect(api.find('GET', '/api/v1/auth/me')).toHaveLength(1)
    expect(api.find('GET', '/api/v1/secrets')).toHaveLength(0)
  })

  it('lets a session the cookie carries straight through', async () => {
    const api = fakeApi({ signedIn: true })
    api.secrets.push({
      key: 'jellyfin/DB_PASSWORD',
      comment: 'db',
      versions: ['x'],
      updatedAt: '2026-09-12T09:00:00.000Z',
    })
    const app = renderApp(api, '/secrets')
    await screen.findByText('DB_PASSWORD')
    expect(app.location().pathname).toBe('/secrets')
    expect(screen.getByRole('link', { name: 'Hearthkey home' })).toBeInTheDocument()
  })

  it('sends a fresh server to setup and an installed one away from it', async () => {
    const fresh = fakeApi({ setupRequired: true })
    const app = renderApp(fresh, '/login')
    await screen.findByRole('heading', { name: 'Create the admin account' })
    expect(app.location().pathname).toBe('/setup')
    app.unmount()

    const installed = fakeApi()
    const second = renderApp(installed, '/setup')
    await screen.findByRole('heading', { name: 'Sign in' })
    expect(second.location().pathname).toBe('/login')
  })

  it('redirects home to secrets and a signed-in visitor away from sign-in', async () => {
    const api = fakeApi({ signedIn: true })
    const app = renderApp(api, '/login?redirect=/identities')
    await waitFor(() => expect(app.location().pathname).toBe('/identities'))
    app.unmount()
    const home = renderApp(api, '/')
    await waitFor(() => expect(home.location().pathname).toBe('/secrets'))
  })

  it('only follows in-app redirects', async () => {
    // The app encodes the parameter itself; these are what a crafted link carries.
    for (const target of ['https%3A%2F%2Fevil.example%2F', '%2F%2Fevil.example', '%2Fidentities']) {
      const app = renderApp(fakeApi({ signedIn: true }), `/login?redirect=${target}`)
      await waitFor(() => expect(app.location().pathname).not.toBe('/login'))
      expect(app.location().pathname).toBe(target === '%2Fidentities' ? '/identities' : '/secrets')
      app.unmount()
    }
  })
})
