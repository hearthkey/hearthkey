// @vitest-environment jsdom
import { describe, expect, it } from 'vitest'
import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { fakeApi, renderApp, secretsPath, type FakeInvitation } from '@/test/harness'

function pendingInvite(overrides: Partial<FakeInvitation> = {}) {
  const api = fakeApi()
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

  it('drops the token from the address bar once it has been read', async () => {
    const api = pendingInvite()
    renderApp(api, '/invite/hki_abc123')
    await screen.findByRole('heading', { name: 'Join Hearthkey' })
    expect(window.location.pathname).toBe('/invite')
    expect(JSON.stringify(window.history.state ?? null)).not.toContain('hki_abc123')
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
