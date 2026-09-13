// @vitest-environment jsdom
import { describe, expect, it } from 'vitest'
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { fakeApi, renderApp, type FakeApi } from '@/test/harness'

function seeded() {
  const api = fakeApi({ signedIn: true })
  api.identities.push({
    id: 'id-1',
    name: 'jellyfin',
    clientId: 'client-1',
    allowPatterns: ['jellyfin/*', 'shared/TZ'],
    lastLoginAt: null,
  })
  return api
}

async function openPage(api: FakeApi) {
  const app = renderApp(api, '/identities')
  await screen.findByText('jellyfin')
  return app
}

describe('identities', () => {
  it('lists identities with their patterns', async () => {
    await openPage(seeded())
    expect(screen.getByText('client-1')).toBeInTheDocument()
    expect(screen.getByText('jellyfin/*')).toBeInTheDocument()
    expect(screen.getByText('never')).toBeInTheDocument()
  })

  it('creates an identity and shows its secret once', async () => {
    const api = seeded()
    await openPage(api)
    const user = userEvent.setup()
    await user.click(screen.getByRole('button', { name: 'New identity' }))
    const sheet = await screen.findByRole('dialog')
    await user.type(within(sheet).getByLabelText(/^Name/), 'homeassistant')
    await user.type(within(sheet).getByLabelText(/May read/), 'homeassistant/*\nshared/TZ')
    await user.click(within(sheet).getByRole('button', { name: 'Create identity' }))

    await screen.findByRole('heading', { name: 'homeassistant is ready' })
    const [post] = api.find('POST', '/api/v1/identities')
    expect(post.body).toEqual({
      name: 'homeassistant',
      allowPatterns: ['homeassistant/*', 'shared/TZ'],
    })
    expect(screen.getByText('secret-id-1')).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: 'I have saved it' }))
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())
    expect(document.body.textContent).not.toContain('secret-id-1')
  })

  it('explains a duplicate name', async () => {
    const api = seeded()
    await openPage(api)
    const user = userEvent.setup()
    await user.click(screen.getByRole('button', { name: 'New identity' }))
    const sheet = await screen.findByRole('dialog')
    await user.type(within(sheet).getByLabelText(/^Name/), 'jellyfin')
    await user.click(within(sheet).getByRole('button', { name: 'Create identity' }))
    expect(
      await within(sheet).findByText('An identity with that name already exists.'),
    ).toBeInTheDocument()
  })

  it('edits patterns inline and confirms the save', async () => {
    const api = seeded()
    await openPage(api)
    const user = userEvent.setup()
    await user.click(screen.getByRole('button', { name: 'Edit' }))
    const patterns = screen.getByLabelText(/May read/)
    await user.clear(patterns)
    await user.type(patterns, 'jellyfin/*')
    await user.click(screen.getByRole('button', { name: 'Save' }))

    expect(await screen.findByRole('status')).toHaveTextContent('Saved')
    const [patch] = api.find('PATCH', '/api/v1/identities/id-1')
    expect(patch.body).toEqual({ allowPatterns: ['jellyfin/*'] })
    expect(screen.queryByText('shared/TZ')).not.toBeInTheDocument()
  })

  it('cancels an edit without writing', async () => {
    const api = seeded()
    await openPage(api)
    const user = userEvent.setup()
    await user.click(screen.getByRole('button', { name: 'Edit' }))
    await user.click(screen.getByRole('button', { name: 'Cancel' }))
    expect(screen.queryByRole('status')).not.toBeInTheDocument()
    expect(api.find('PATCH', '/api/v1/identities/id-1')).toHaveLength(0)
  })

  it('rotates and deletes through confirm dialogs', async () => {
    const api = seeded()
    await openPage(api)
    const user = userEvent.setup()
    await user.click(screen.getByRole('button', { name: 'Rotate secret' }))
    let confirm = await screen.findByRole('alertdialog')
    await user.click(within(confirm).getByRole('button', { name: 'Rotate secret' }))
    await screen.findByRole('heading', { name: 'New secret for jellyfin' })
    expect(screen.getByText('rotated-id-1')).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: 'I have saved it' }))

    await user.click(await screen.findByRole('button', { name: 'Delete' }))
    confirm = await screen.findByRole('alertdialog')
    await user.click(within(confirm).getByRole('button', { name: 'Delete' }))
    await screen.findByText('No identities yet.')
    expect(api.find('DELETE', '/api/v1/identities/id-1')).toHaveLength(1)
  })
})
