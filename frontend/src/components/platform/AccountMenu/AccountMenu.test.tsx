// @vitest-environment jsdom
// The account menu sits in the shell of every signed-in page, so it is
// exercised from a project's secrets page through the real router.
import { describe, expect, it } from 'vitest'
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { fakeApi, renderApp, secretsPath, type FakeApi } from '@/test/harness'

async function openMenu(api: FakeApi) {
  const app = renderApp(api, secretsPath())
  await screen.findByText('No secrets yet.')
  const user = userEvent.setup()
  await user.click(screen.getByRole('button', { name: 'Account: Ada Lovelace' }))
  await screen.findByRole('menu')
  return { app, user }
}

describe('sign out', () => {
  it('asks the server to revoke the session and lands on sign-in', async () => {
    const api = fakeApi({ signedIn: true })
    const { app, user } = await openMenu(api)
    await user.click(screen.getByRole('menuitem', { name: 'Sign out' }))
    await waitFor(() => expect(app.location().pathname).toBe('/login'))
    expect(api.find('POST', '/api/v1/auth/logout')).toHaveLength(1)
    expect(api.session).toBeNull()
  })

  it('stays signed in when the server cannot be reached, and offers a retry', async () => {
    const api = fakeApi({ signedIn: true })
    const { app, user } = await openMenu(api)
    api.outage = true
    await user.click(screen.getByRole('menuitem', { name: 'Sign out' }))
    const dialog = await screen.findByRole('alertdialog', { name: 'Still signed in' })
    expect(within(dialog).getByText('The server could not be reached.')).toBeInTheDocument()
    expect(app.location().pathname).toBe(secretsPath())
    expect(api.session).not.toBeNull()

    api.outage = false
    await user.click(within(dialog).getByRole('button', { name: 'Try again' }))
    await waitFor(() => expect(app.location().pathname).toBe('/login'))
    expect(api.find('POST', '/api/v1/auth/logout')).toHaveLength(2)
    expect(api.session).toBeNull()
  })

  it('lets the user cancel and keep working after a failed sign-out', async () => {
    const api = fakeApi({ signedIn: true })
    const { app, user } = await openMenu(api)
    api.outage = true
    await user.click(screen.getByRole('menuitem', { name: 'Sign out' }))
    const dialog = await screen.findByRole('alertdialog', { name: 'Still signed in' })
    await user.click(within(dialog).getByRole('button', { name: 'Cancel' }))
    await waitFor(() => expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument())
    expect(app.location().pathname).toBe(secretsPath())
    expect(screen.getByRole('button', { name: 'Account: Ada Lovelace' })).toBeInTheDocument()
  })

  it('forgets a session the server has already dropped', async () => {
    const api = fakeApi({ signedIn: true })
    const { app, user } = await openMenu(api)
    api.session = null // expired or revoked elsewhere since the page loaded
    await user.click(screen.getByRole('menuitem', { name: 'Sign out' }))
    await waitFor(() => expect(app.location().pathname).toBe('/login'))
    expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument()
  })

  it('keeps the sign-out-everywhere dialog open with the error when the server is down', async () => {
    const api = fakeApi({ signedIn: true })
    const { app, user } = await openMenu(api)
    await user.click(screen.getByRole('menuitem', { name: 'Sign out everywhere…' }))
    const dialog = await screen.findByRole('alertdialog', { name: 'Sign out everywhere?' })
    api.outage = true
    await user.click(within(dialog).getByRole('button', { name: 'Sign out everywhere' }))
    await within(dialog).findByText('The server could not be reached.')
    expect(app.location().pathname).toBe(secretsPath())
    expect(api.session).not.toBeNull()
  })
})

describe('change password', () => {
  it('drops what was typed when the dialog is cancelled', async () => {
    const api = fakeApi({ signedIn: true })
    const { user } = await openMenu(api)
    await user.click(screen.getByRole('menuitem', { name: 'Change password…' }))
    let dialog = await screen.findByRole('dialog', { name: 'Change password' })
    await user.type(within(dialog).getByLabelText('Current password'), 'correct horse battery')
    await user.type(within(dialog).getByLabelText(/^New password/), 'new password 1')
    await user.type(within(dialog).getByLabelText('Confirm new password'), 'new password 2')
    await user.click(within(dialog).getByRole('button', { name: 'Cancel' }))
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())

    await user.click(screen.getByRole('button', { name: 'Account: Ada Lovelace' }))
    await user.click(await screen.findByRole('menuitem', { name: 'Change password…' }))
    dialog = await screen.findByRole('dialog', { name: 'Change password' })
    expect(within(dialog).getByLabelText('Current password')).toHaveValue('')
    expect(within(dialog).getByLabelText(/^New password/)).toHaveValue('')
    expect(within(dialog).getByLabelText('Confirm new password')).toHaveValue('')
    expect(api.find('PUT', '/api/v1/auth/password')).toHaveLength(0)
  })

  it('drops what was typed after a refused change is dismissed with Escape', async () => {
    const api = fakeApi({ signedIn: true })
    const { user } = await openMenu(api)
    await user.click(screen.getByRole('menuitem', { name: 'Change password…' }))
    let dialog = await screen.findByRole('dialog', { name: 'Change password' })
    await user.type(within(dialog).getByLabelText('Current password'), 'wrong')
    await user.type(within(dialog).getByLabelText(/^New password/), 'new password 1')
    await user.type(within(dialog).getByLabelText('Confirm new password'), 'new password 1')
    await user.click(within(dialog).getByRole('button', { name: 'Change password' }))
    await within(dialog).findByText('The current password is incorrect.')
    await user.keyboard('{Escape}')
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())

    await user.click(screen.getByRole('button', { name: 'Account: Ada Lovelace' }))
    await user.click(await screen.findByRole('menuitem', { name: 'Change password…' }))
    dialog = await screen.findByRole('dialog', { name: 'Change password' })
    expect(within(dialog).getByLabelText('Current password')).toHaveValue('')
    expect(within(dialog).queryByText('The current password is incorrect.')).not.toBeInTheDocument()
  })
})
