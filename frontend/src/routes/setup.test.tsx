// @vitest-environment jsdom
import { describe, expect, it } from 'vitest'
import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { fakeApi, renderApp } from '@/test/harness'

describe('setup', () => {
  it('creates the admin account as a cookie session and lands on secrets', async () => {
    const api = fakeApi({ setupRequired: true })
    const app = renderApp(api, '/setup')
    const user = userEvent.setup()
    await screen.findByRole('heading', { name: 'Create the admin account' })

    await user.type(screen.getByLabelText('Email'), 'admin@example.com')
    await user.type(screen.getByLabelText(/^Name/), 'Admin')
    await user.type(screen.getByLabelText(/^Password/), 'correct horse battery')
    await user.type(screen.getByLabelText('Confirm password'), 'correct horse battery')
    await user.click(screen.getByRole('button', { name: 'Create account and sign in' }))

    await waitFor(() => expect(app.location().pathname).toBe('/secrets'))
    const [call] = api.find('POST', '/api/v1/setup')
    expect(call.body).toEqual({
      email: 'admin@example.com',
      password: 'correct horse battery',
      displayName: 'Admin',
      cookie: true,
    })
    await screen.findByText('No secrets yet.')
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
