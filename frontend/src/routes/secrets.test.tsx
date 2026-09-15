// @vitest-environment jsdom
import { describe, expect, it } from 'vitest'
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { fakeApi, renderApp, type FakeApi } from '@/test/harness'

function seeded() {
  const api = fakeApi({ signedIn: true })
  const at = '2026-09-12T09:00:00.000Z'
  api.secrets.push(
    {
      key: 'jellyfin/DB_PASSWORD',
      comment: 'database',
      versions: ['hunter2', 'hunter3'],
      updatedAt: at,
    },
    { key: 'jellyfin/API_KEY', comment: '', versions: ['k'], updatedAt: at },
    { key: 'homeassistant/TOKEN', comment: '', versions: ['t'], updatedAt: at },
  )
  return api
}

async function openPage(api: FakeApi) {
  const app = renderApp(api, '/secrets')
  await screen.findByText('DB_PASSWORD')
  return app
}

describe('secrets', () => {
  it('lists keys without values', async () => {
    const api = seeded()
    await openPage(api)
    expect(screen.getByText('3 keys')).toBeInTheDocument()
    expect(screen.getByText('database')).toBeInTheDocument()
    const listing = api.find('GET', '/api/v1/secrets')
    expect(listing).toHaveLength(1)
    expect(listing[0].query.has('prefix')).toBe(false)
    expect(document.body.textContent).not.toContain('hunter')
  })

  it('asks the server for a prefix instead of filtering what it has', async () => {
    const api = seeded()
    await openPage(api)
    const user = userEvent.setup()
    await user.type(screen.getByPlaceholderText(/Filter by prefix/), 'jellyfin/')
    await waitFor(() =>
      expect(
        api.find('GET', '/api/v1/secrets').some((c) => c.query.get('prefix') === 'jellyfin/'),
      ).toBe(true),
    )
    await waitFor(() => expect(screen.queryByText('TOKEN')).not.toBeInTheDocument())
    expect(screen.getByText('2 of 3 keys')).toBeInTheDocument()
  })

  it('reaches keys past the row cap through the prefix', async () => {
    const api = seeded()
    api.limit = 2
    await openPage(api)
    expect(screen.getByText('2+ keys')).toBeInTheDocument()
    expect(screen.getByText(/Showing the first 2 keys\./)).toBeInTheDocument()
    const user = userEvent.setup()
    await user.type(screen.getByPlaceholderText(/Filter by prefix/), 'homeassistant/')
    await screen.findByText('TOKEN')
  })

  it('creates a secret from the sheet', async () => {
    const api = seeded()
    await openPage(api)
    const user = userEvent.setup()
    await user.click(screen.getByRole('button', { name: 'New secret' }))
    const sheet = await screen.findByRole('dialog')
    await user.type(within(sheet).getByLabelText(/^Key/), 'shared/TZ')
    await user.click(within(sheet).getByLabelText(/^Value/))
    await user.keyboard('UTC')
    await user.type(within(sheet).getByLabelText(/^Comment/), 'timezone')
    await user.click(within(sheet).getByRole('button', { name: 'Create' }))

    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())
    const [put] = api.find('PUT', '/api/v1/secrets/shared%2FTZ')
    expect(put.body).toEqual({ value: 'UTC', comment: 'timezone' })
    await screen.findByText('TZ')
    expect(screen.getByText('4 keys')).toBeInTheDocument()
  })

  it('shows what the server flagged and saves on the second try', async () => {
    const api = seeded()
    await openPage(api)
    const user = userEvent.setup()
    await user.click(screen.getByRole('button', { name: 'New secret' }))
    const sheet = await screen.findByRole('dialog')
    await user.type(within(sheet).getByLabelText(/^Key/), 'db:HOST')
    await user.click(within(sheet).getByLabelText(/^Value/))
    await user.keyboard('h')
    await user.click(within(sheet).getByRole('button', { name: 'Create' }))

    // Refused once: the findings are listed, nothing was written, and the
    // button now says what the next click does.
    expect(await within(sheet).findByText('A key cannot contain a colon.')).toBeInTheDocument()
    expect(within(sheet).getByText(/flagged this key/)).toBeInTheDocument()
    expect(api.secrets.some((s) => s.key === 'db:HOST')).toBe(false)
    expect(api.find('PUT', '/api/v1/secrets/db%3AHOST')[0].body).toEqual({
      value: 'h',
      comment: '',
    })

    await user.click(within(sheet).getByRole('button', { name: 'Save anyway' }))
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())
    const puts = api.find('PUT', '/api/v1/secrets/db%3AHOST')
    expect(puts).toHaveLength(2)
    expect(puts[1].body).toEqual({ value: 'h', comment: '', acknowledgeWarnings: true })
    await screen.findByText('db:HOST')
  })

  it('forgets the acknowledgement when the key changes', async () => {
    const api = seeded()
    await openPage(api)
    const user = userEvent.setup()
    await user.click(screen.getByRole('button', { name: 'New secret' }))
    const sheet = await screen.findByRole('dialog')
    await user.type(within(sheet).getByLabelText(/^Key/), 'db:HOST')
    await user.click(within(sheet).getByLabelText(/^Value/))
    await user.keyboard('h')
    await user.click(within(sheet).getByRole('button', { name: 'Create' }))
    await within(sheet).findByRole('button', { name: 'Save anyway' })
    await user.type(within(sheet).getByLabelText(/^Key/), '2')
    expect(within(sheet).getByRole('button', { name: 'Create' })).toBeInTheDocument()
    expect(within(sheet).queryByText(/flagged this key/)).not.toBeInTheDocument()
  })

  it('rejects a malformed key before sending it', async () => {
    const api = seeded()
    await openPage(api)
    const user = userEvent.setup()
    await user.click(screen.getByRole('button', { name: 'New secret' }))
    const sheet = await screen.findByRole('dialog')
    await user.type(within(sheet).getByLabelText(/^Key/), 'jellyfin/*')
    expect(await within(sheet).findByText(/cannot contain \*/)).toBeInTheDocument()
    expect(within(sheet).getByRole('button', { name: 'Create' })).toBeDisabled()
  })

  it('loads a value only on reveal, and hides it again', async () => {
    const api = seeded()
    await openPage(api)
    const user = userEvent.setup()
    await user.click(screen.getByRole('button', { name: 'jellyfin/DB_PASSWORD' }))
    const sheet = await screen.findByRole('dialog')
    expect(api.find('GET', '/api/v1/secrets/jellyfin%2FDB_PASSWORD')).toHaveLength(0)
    expect(within(sheet).getByLabelText(/^Value/)).toHaveValue('••••••••')

    await user.click(within(sheet).getByRole('button', { name: 'Reveal' }))
    await waitFor(() => expect(within(sheet).getByLabelText(/^Value/)).toHaveValue('hunter3'))
    expect(api.find('GET', '/api/v1/secrets/jellyfin%2FDB_PASSWORD')).toHaveLength(1)
    await user.click(within(sheet).getByRole('button', { name: 'Hide' }))
    expect(within(sheet).getByLabelText(/^Value/)).toHaveValue('••••••••')
  })

  it('deletes through the confirm dialog', async () => {
    const api = seeded()
    await openPage(api)
    const user = userEvent.setup()
    await user.click(screen.getByRole('button', { name: 'jellyfin/API_KEY' }))
    const sheet = await screen.findByRole('dialog')
    await user.click(within(sheet).getByRole('button', { name: 'Delete' }))
    const confirm = await screen.findByRole('alertdialog')
    await user.click(within(confirm).getByRole('button', { name: 'Delete' }))
    await waitFor(() => expect(screen.queryByText('API_KEY')).not.toBeInTheDocument())
    expect(api.find('DELETE', '/api/v1/secrets/jellyfin%2FAPI_KEY')).toHaveLength(1)
  })
})
