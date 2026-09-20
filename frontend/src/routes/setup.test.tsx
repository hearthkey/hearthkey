// @vitest-environment jsdom
import { describe, expect, it } from 'vitest'
import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { fakeApi, renderApp, secretsPath } from '@/test/harness'

describe('setup', () => {
  it('creates the admin account as a cookie session and lands in the only project', async () => {
    const api = fakeApi({ setupRequired: true })
    const app = renderApp(api, '/setup')
    const user = userEvent.setup()
    await screen.findByRole('heading', { name: 'Create the admin account' })

    await user.type(screen.getByLabelText('Email'), 'admin@example.com')
    await user.type(screen.getByLabelText('First name'), 'Ada')
    await user.type(screen.getByLabelText('Last name'), 'Lovelace')
    await user.type(screen.getByLabelText(/^Password/), 'correct horse battery')
    await user.type(screen.getByLabelText('Confirm password'), 'correct horse battery')
    await user.click(screen.getByRole('button', { name: 'Create account and sign in' }))

    await waitFor(() => expect(app.location().pathname).toBe(secretsPath()))
    const [call] = api.find('POST', '/api/v1/setup')
    expect(call.body).toEqual({
      email: 'admin@example.com',
      password: 'correct horse battery',
      firstName: 'Ada',
      lastName: 'Lovelace',
      cookie: true,
    })
    await screen.findByText('No secrets yet.')
    // The shell names the account by the derived display name.
    expect(screen.getByLabelText('Account: Ada Lovelace')).toBeInTheDocument()
  })

  it('requires both names', async () => {
    const api = fakeApi({ setupRequired: true })
    renderApp(api, '/setup')
    const user = userEvent.setup()
    await screen.findByRole('heading', { name: 'Create the admin account' })
    expect(screen.getByLabelText('First name')).toBeRequired()
    expect(screen.getByLabelText('Last name')).toBeRequired()
    // A name of spaces passes the browser's check and is refused by the server.
    await user.type(screen.getByLabelText('Email'), 'admin@example.com')
    await user.type(screen.getByLabelText('First name'), 'Ada')
    await user.type(screen.getByLabelText('Last name'), '   ')
    await user.type(screen.getByLabelText(/^Password/), 'correct horse battery')
    await user.type(screen.getByLabelText('Confirm password'), 'correct horse battery')
    await user.click(screen.getByRole('button', { name: 'Create account and sign in' }))
    expect(await screen.findByText('A last name is required.')).toBeInTheDocument()
  })

  it('refuses mismatched passwords before asking the server', async () => {
    const api = fakeApi({ setupRequired: true })
    renderApp(api, '/setup')
    const user = userEvent.setup()
    await screen.findByRole('heading', { name: 'Create the admin account' })
    await user.type(screen.getByLabelText(/^Password/), 'correct horse battery')
    await user.type(screen.getByLabelText('Confirm password'), 'correct horse')
    expect(await screen.findByText('The passwords do not match.')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Create account and sign in' })).toBeDisabled()
    expect(api.find('POST', '/api/v1/setup')).toHaveLength(0)
  })
})
