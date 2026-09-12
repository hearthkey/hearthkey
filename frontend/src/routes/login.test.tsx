// @vitest-environment jsdom
import { describe, expect, it } from 'vitest'
import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { fakeApi, renderApp } from '@/test/harness'

async function signIn(password: string) {
  const user = userEvent.setup()
  await screen.findByRole('heading', { name: 'Sign in' })
  await user.type(screen.getByLabelText('Email'), 'admin@example.com')
  await user.type(screen.getByLabelText('Password'), password)
  await user.click(screen.getByRole('button', { name: 'Sign in' }))
}

describe('login', () => {
  it('explains a wrong password and stays put', async () => {
    const api = fakeApi()
    const app = renderApp(api, '/login')
    await signIn('wrong')
    expect(await screen.findByText('That email and password do not match.')).toBeInTheDocument()
    expect(app.location().pathname).toBe('/login')
  })

  it('asks for a cookie session and returns to the page that sent it here', async () => {
    const api = fakeApi()
    api.identities.push({
      id: 'id-1',
      name: 'jellyfin',
      clientId: 'client-1',
      allowPatterns: ['jellyfin/*'],
      lastLoginAt: null,
    })
    const app = renderApp(api, '/login?redirect=/identities')
    await signIn('correct horse battery')
    await waitFor(() => expect(app.location().pathname).toBe('/identities'))
    const [call] = api.find('POST', '/api/v1/auth/login')
    expect(call.body).toEqual({
      email: 'admin@example.com',
      password: 'correct horse battery',
      cookie: true,
    })
    // The shell shows the signed-in account and the page its data.
    await screen.findByText('jellyfin')
    expect(screen.getByRole('link', { name: 'Hearthkey home' })).toBeInTheDocument()
  })
})
