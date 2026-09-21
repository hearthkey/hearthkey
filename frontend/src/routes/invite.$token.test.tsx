// @vitest-environment jsdom
import { describe, expect, it } from 'vitest'
import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import {
  fakeApi,
  renderApp,
  renderAppInBrowser,
  secretsPath,
  storedText,
  type FakeInvitation,
} from '@/test/harness'

function pendingInvite(overrides: Partial<FakeInvitation> = {}, signedIn = false) {
  const api = fakeApi({ signedIn })
  api.invitations.push({
    token: 'hki_abc123',
    email: 'dana@example.com',
    invitedByName: 'Erik Steinke',
    status: 'pending',
    ...overrides,
  })
  return api
}

describe('invite', () => {
  it('greets the invited person and creates their account', async () => {
    const user = userEvent.setup()
    const api = pendingInvite()
    const app = renderApp(api, '/invite/hki_abc123')
    await screen.findByRole('heading', { name: 'Join Hearthkey' })
    expect(screen.getByText('Erik Steinke')).toBeInTheDocument()
    expect(screen.getByText('dana@example.com')).toBeInTheDocument()

    await user.type(screen.getByLabelText('First name'), 'Dana')
    await user.type(screen.getByLabelText('Last name'), 'Okafor')
    await user.type(screen.getByLabelText('Password'), 'correct horse battery')
    await user.type(screen.getByLabelText('Password again'), 'correct horse battery')
    await user.click(screen.getByRole('button', { name: 'Create account' }))

    await waitFor(() => expect(app.location().pathname).toBe(secretsPath()))
    const [call] = api.find('POST', '/api/v1/invitations/hki_abc123:accept')
    expect(call.body).toEqual({
      firstName: 'Dana',
      lastName: 'Okafor',
      password: 'correct horse battery',
      cookie: true,
    })
    expect(api.invitations[0].status).toBe('used')
  })

  it('refuses mismatched passwords before asking the server', async () => {
    const user = userEvent.setup()
    const api = pendingInvite()
    renderApp(api, '/invite/hki_abc123')
    await screen.findByRole('heading', { name: 'Join Hearthkey' })
    await user.type(screen.getByLabelText('Password'), 'correct horse battery')
    await user.type(screen.getByLabelText('Password again'), 'correct horse')
    expect(await screen.findByText('The passwords do not match.')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Create account' })).toBeDisabled()
    expect(api.find('POST', '/api/v1/invitations/hki_abc123:accept')).toHaveLength(0)
  })

  it('shows the one dead-link message for a token that was never valid', async () => {
    const api = fakeApi()
    renderApp(api, '/invite/does-not-exist')
    await screen.findByRole('heading', { name: 'This link no longer works' })
    expect(
      screen.getByText('It may have been used already, replaced by a newer one, or expired.'),
    ).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'Go to sign in' })).toBeInTheDocument()
  })

  it('shows the same dead-link message for an expired token', async () => {
    const api = pendingInvite({ status: 'expired' })
    renderApp(api, '/invite/hki_abc123')
    await screen.findByRole('heading', { name: 'This link no longer works' })
  })

  it('shows the same dead-link message for an already-used token', async () => {
    const api = pendingInvite({ status: 'used' })
    renderApp(api, '/invite/hki_abc123')
    await screen.findByRole('heading', { name: 'This link no longer works' })
  })

  it('switches to the dead-link message if the token dies between load and submit', async () => {
    const user = userEvent.setup()
    const api = pendingInvite()
    renderApp(api, '/invite/hki_abc123')
    await screen.findByRole('heading', { name: 'Join Hearthkey' })
    api.invitations[0].status = 'used'
    await user.type(screen.getByLabelText('First name'), 'Dana')
    await user.type(screen.getByLabelText('Last name'), 'Okafor')
    await user.type(screen.getByLabelText('Password'), 'correct horse battery')
    await user.type(screen.getByLabelText('Password again'), 'correct horse battery')
    await user.click(screen.getByRole('button', { name: 'Create account' }))
    await screen.findByRole('heading', { name: 'This link no longer works' })
  })

  it('sends a new account with a step still to take to sign in, not straight in', async () => {
    const user = userEvent.setup()
    const api = pendingInvite({ mfaEnrollmentRequired: true })
    renderApp(api, '/invite/hki_abc123')
    await screen.findByRole('heading', { name: 'Join Hearthkey' })
    await user.type(screen.getByLabelText('First name'), 'Dana')
    await user.type(screen.getByLabelText('Last name'), 'Okafor')
    await user.type(screen.getByLabelText('Password'), 'correct horse battery')
    await user.type(screen.getByLabelText('Password again'), 'correct horse battery')
    await user.click(screen.getByRole('button', { name: 'Create account' }))
    await screen.findByRole('heading', { name: 'Account created' })
    expect(screen.getByRole('link', { name: 'Go to sign in' })).toBeInTheDocument()
  })
})

/**
 * The same link on a browser history, which is the only place the token is
 * really dropped: a memory history never sees the rewrite, so it cannot tell
 * a page that survives one from a page the router then redirects away.
 */
describe('invite, opened from an email on a browser history', () => {
  it('shows the form with no session, and no token anywhere afterwards', async () => {
    const api = pendingInvite()
    const app = renderAppInBrowser(api, '/invite/hki_abc123')
    await screen.findByRole('heading', { name: 'Join Hearthkey' })
    expect(screen.queryByRole('heading', { name: 'Sign in' })).not.toBeInTheDocument()
    expect(window.location.pathname).toBe('/invite')
    expect(window.location.href).not.toContain('hki_abc123')
    expect(JSON.stringify(window.history.state ?? null)).not.toContain('hki_abc123')
    expect(JSON.stringify(app.location())).not.toContain('hki_abc123')
    expect(storedText()).not.toContain('hki_abc123')
  })

  it('opens for a visitor who is signed in as somebody else', async () => {
    const api = pendingInvite({}, true)
    renderAppInBrowser(api, '/invite/hki_abc123')
    await screen.findByRole('heading', { name: 'Join Hearthkey' })
    expect(window.location.pathname).toBe('/invite')
  })

  it('still sends the token to the server when the form is submitted', async () => {
    const user = userEvent.setup()
    const api = pendingInvite()
    renderAppInBrowser(api, '/invite/hki_abc123')
    await screen.findByRole('heading', { name: 'Join Hearthkey' })
    await user.type(screen.getByLabelText('First name'), 'Dana')
    await user.type(screen.getByLabelText('Last name'), 'Okafor')
    await user.type(screen.getByLabelText('Password'), 'correct horse battery')
    await user.type(screen.getByLabelText('Password again'), 'correct horse battery')
    await user.click(screen.getByRole('button', { name: 'Create account' }))
    await waitFor(() =>
      expect(api.find('POST', '/api/v1/invitations/hki_abc123:accept')).toHaveLength(1),
    )
    expect(api.invitations[0].status).toBe('used')
  })

  it('never puts the token in the query cache at all', async () => {
    const api = pendingInvite()
    const app = renderAppInBrowser(api, '/invite/hki_abc123')
    await screen.findByRole('heading', { name: 'Join Hearthkey' })
    const cached = app.queryClient
      .getQueryCache()
      .getAll()
      .map((q) => ({ key: q.queryKey, data: q.state.data }))
    expect(JSON.stringify(cached)).not.toContain('hki_abc123')
  })

  it('shows the dead-link panel for a token that was never valid', async () => {
    renderAppInBrowser(fakeApi(), '/invite/hki_nope')
    await screen.findByRole('heading', { name: 'This link no longer works' })
    expect(window.location.pathname).toBe('/invite')
  })

  it('shows the dead-link panel when the tokenless page is reloaded', async () => {
    // A reload arrives with the bare path and nothing else: the token is not
    // recoverable, by design, and the person opens the link in the mail again.
    renderAppInBrowser(pendingInvite(), '/invite')
    await screen.findByRole('heading', { name: 'This link no longer works' })
    expect(screen.queryByRole('heading', { name: 'Join Hearthkey' })).not.toBeInTheDocument()
  })
})
