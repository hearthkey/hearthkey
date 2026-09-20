// @vitest-environment jsdom
import { describe, expect, it } from 'vitest'
import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { fakeApi, renderApp } from '@/test/harness'

function pendingReset() {
  const api = fakeApi()
  api.passwordResets.push({ token: 'hkr_xyz', status: 'pending' })
  return api
}

describe('reset-password', () => {
  it('changes the password and points back to sign in', async () => {
    const user = userEvent.setup()
    const api = pendingReset()
    renderApp(api, '/reset-password/hkr_xyz')
    await screen.findByRole('heading', { name: 'Choose a new password' })

    await user.type(screen.getByLabelText('Password'), 'correct horse battery')
    await user.type(screen.getByLabelText('Password again'), 'correct horse battery')
    await user.click(screen.getByRole('button', { name: 'Change password' }))

    await screen.findByRole('heading', { name: 'Password changed' })
    const [call] = api.find('POST', '/api/v1/auth/password/reset')
    expect(call.body).toEqual({ token: 'hkr_xyz', newPassword: 'correct horse battery' })
    expect(api.passwordResets[0].status).toBe('used')
    expect(screen.getByRole('link', { name: 'Go to sign in' })).toBeInTheDocument()
  })

  it('refuses mismatched passwords before asking the server', async () => {
    const user = userEvent.setup()
    const api = pendingReset()
    renderApp(api, '/reset-password/hkr_xyz')
    await screen.findByRole('heading', { name: 'Choose a new password' })
    await user.type(screen.getByLabelText('Password'), 'correct horse battery')
    await user.type(screen.getByLabelText('Password again'), 'correct horse')
    expect(await screen.findByText('The passwords do not match.')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Change password' })).toBeDisabled()
    expect(api.find('POST', '/api/v1/auth/password/reset')).toHaveLength(0)
  })

  it('drops the token from the address bar once it has been read', async () => {
    renderApp(pendingReset(), '/reset-password/hkr_xyz')
    await screen.findByRole('heading', { name: 'Choose a new password' })
    expect(window.location.pathname).toBe('/reset-password')
    expect(JSON.stringify(window.history.state ?? null)).not.toContain('hkr_xyz')
  })

  it('shows the form for a token that was never valid, and the dead-link message only once tried', async () => {
    const user = userEvent.setup()
    const api = fakeApi()
    renderApp(api, '/reset-password/does-not-exist')
    await screen.findByRole('heading', { name: 'Choose a new password' })
    await user.type(screen.getByLabelText('Password'), 'correct horse battery')
    await user.type(screen.getByLabelText('Password again'), 'correct horse battery')
    await user.click(screen.getByRole('button', { name: 'Change password' }))
    await screen.findByRole('heading', { name: 'This link no longer works' })
    expect(
      screen.getByText('It may have been used already, replaced by a newer one, or expired.'),
    ).toBeInTheDocument()
  })

  it('shows the same dead-link message for an expired token', async () => {
    const user = userEvent.setup()
    const api = fakeApi()
    api.passwordResets.push({ token: 'hkr_xyz', status: 'expired' })
    renderApp(api, '/reset-password/hkr_xyz')
    await screen.findByRole('heading', { name: 'Choose a new password' })
    await user.type(screen.getByLabelText('Password'), 'correct horse battery')
    await user.type(screen.getByLabelText('Password again'), 'correct horse battery')
    await user.click(screen.getByRole('button', { name: 'Change password' }))
    await screen.findByRole('heading', { name: 'This link no longer works' })
  })

  it('shows the same dead-link message for an already-used token', async () => {
    const user = userEvent.setup()
    const api = fakeApi()
    api.passwordResets.push({ token: 'hkr_xyz', status: 'used' })
    renderApp(api, '/reset-password/hkr_xyz')
    await screen.findByRole('heading', { name: 'Choose a new password' })
    await user.type(screen.getByLabelText('Password'), 'correct horse battery')
    await user.type(screen.getByLabelText('Password again'), 'correct horse battery')
    await user.click(screen.getByRole('button', { name: 'Change password' }))
    await screen.findByRole('heading', { name: 'This link no longer works' })
  })
})
