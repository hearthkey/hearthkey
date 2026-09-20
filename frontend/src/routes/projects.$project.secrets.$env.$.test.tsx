// @vitest-environment jsdom
import { describe, expect, it } from 'vitest'
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { fakeApi, renderApp, secretsPath, type FakeApi } from '@/test/harness'

const listPath = '/api/v1/projects/homelab/environments/dev/secrets'

function seeded() {
  const api = fakeApi({ signedIn: true })
  const at = '2026-09-12T09:00:00.000Z'
  api.secrets.push(
    { key: 'DB_PASSWORD', comment: 'database', versions: ['hunter2', 'hunter3'], updatedAt: at },
    { key: 'API_KEY', comment: '', versions: ['k'], updatedAt: at },
    { key: 'TOKEN', comment: '', versions: ['t'], updatedAt: at },
    // Another environment of the same project: never listed beside the above.
    { key: 'PROD_ONLY', comment: '', versions: ['p'], updatedAt: at, env: 'prod' },
  )
  return api
}

async function openPage(api: FakeApi) {
  const app = renderApp(api, secretsPath())
  await screen.findByText('DB_PASSWORD')
  return app
}

describe('secrets', () => {
  it('lists one environment of one project, without values', async () => {
    const api = seeded()
    await openPage(api)
    expect(screen.getByText('3 keys')).toBeInTheDocument()
    expect(screen.getByText('database')).toBeInTheDocument()
    expect(screen.queryByText('PROD_ONLY')).not.toBeInTheDocument()
    const listing = api.find('GET', listPath)
    expect(listing).toHaveLength(1)
    expect(listing[0].query.get('path')).toBe('/')
    expect(document.body.textContent).not.toContain('hunter')
  })

  it('names the project and the environment in the header', async () => {
    await openPage(seeded())
    const crumbs = screen.getByRole('navigation', { name: 'breadcrumb' })
    expect(within(crumbs).getByText('Homelab')).toBeInTheDocument()
    expect(within(crumbs).getByText('dev')).toBeInTheDocument()
  })

  it('filters the keys the environment holds', async () => {
    const api = seeded()
    await openPage(api)
    const user = userEvent.setup()
    await user.type(screen.getByPlaceholderText('Filter keys'), 'API')
    await waitFor(() => expect(screen.queryByText('TOKEN')).not.toBeInTheDocument())
    expect(screen.getByText('1 of 3 keys')).toBeInTheDocument()
    // Filtering is over what the environment already returned: no second call.
    expect(api.find('GET', listPath)).toHaveLength(1)
  })

  it('creates a secret from the sheet', async () => {
    const api = seeded()
    await openPage(api)
    const user = userEvent.setup()
    await user.click(screen.getByRole('button', { name: 'New secret' }))
    const sheet = await screen.findByRole('dialog')
    await user.type(within(sheet).getByLabelText(/^Key/), 'TZ')
    await user.click(within(sheet).getByLabelText(/^Value/))
    await user.keyboard('UTC')
    await user.type(within(sheet).getByLabelText(/^Comment/), 'timezone')
    await user.click(within(sheet).getByRole('button', { name: 'Create' }))

    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())
    const [put] = api.find('PUT', `${listPath}/TZ`)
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
    await user.type(within(sheet).getByLabelText(/^Key/), 'DB:HOST')
    await user.click(within(sheet).getByLabelText(/^Value/))
    await user.keyboard('h')
    await user.click(within(sheet).getByRole('button', { name: 'Create' }))

    // Refused once: the findings are listed, nothing was written, and the
    // button now says what the next click does.
    expect(await within(sheet).findByText('A key cannot contain a colon.')).toBeInTheDocument()
    expect(within(sheet).getByText(/flagged this key/)).toBeInTheDocument()
    expect(api.secrets.some((s) => s.key === 'DB:HOST')).toBe(false)
    expect(api.find('PUT', `${listPath}/DB%3AHOST`)[0].body).toEqual({ value: 'h', comment: '' })

    await user.click(within(sheet).getByRole('button', { name: 'Save anyway' }))
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())
    const puts = api.find('PUT', `${listPath}/DB%3AHOST`)
    expect(puts).toHaveLength(2)
    expect(puts[1].body).toEqual({ value: 'h', comment: '', acknowledgeWarnings: true })
    await screen.findByText('DB:HOST')
  })

  it('forgets the acknowledgement when the key changes', async () => {
    const api = seeded()
    await openPage(api)
    const user = userEvent.setup()
    await user.click(screen.getByRole('button', { name: 'New secret' }))
    const sheet = await screen.findByRole('dialog')
    await user.type(within(sheet).getByLabelText(/^Key/), 'DB:HOST')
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
    await user.type(within(sheet).getByLabelText(/^Key/), 'A*')
    expect(await within(sheet).findByText(/cannot contain \*/)).toBeInTheDocument()
    expect(within(sheet).getByRole('button', { name: 'Create' })).toBeDisabled()
  })

  it('loads a value only on reveal, and hides it again', async () => {
    const api = seeded()
    await openPage(api)
    const user = userEvent.setup()
    await user.click(screen.getByRole('button', { name: 'DB_PASSWORD' }))
    const sheet = await screen.findByRole('dialog')
    expect(api.find('GET', `${listPath}/DB_PASSWORD`)).toHaveLength(0)
    expect(within(sheet).getByLabelText(/^Value/)).toHaveValue('••••••••')

    await user.click(within(sheet).getByRole('button', { name: 'Reveal' }))
    await waitFor(() => expect(within(sheet).getByLabelText(/^Value/)).toHaveValue('hunter3'))
    expect(api.find('GET', `${listPath}/DB_PASSWORD`)).toHaveLength(1)
    await user.click(within(sheet).getByRole('button', { name: 'Hide' }))
    expect(within(sheet).getByLabelText(/^Value/)).toHaveValue('••••••••')
  })

  it('deletes through the confirm dialog', async () => {
    const api = seeded()
    await openPage(api)
    const user = userEvent.setup()
    await user.click(screen.getByRole('button', { name: 'API_KEY' }))
    const sheet = await screen.findByRole('dialog')
    await user.click(within(sheet).getByRole('button', { name: 'Delete' }))
    const confirm = await screen.findByRole('alertdialog')
    await user.click(within(confirm).getByRole('button', { name: 'Delete' }))
    await waitFor(() => expect(screen.queryByText('API_KEY')).not.toBeInTheDocument())
    expect(api.find('DELETE', `${listPath}/API_KEY`)).toHaveLength(1)
  })

  it('leaves out the controls the caller has no rule for', async () => {
    const api = seeded()
    // A viewer of this environment: they may see the keys and read them, and
    // may neither add nor remove one.
    api.permissions = [{ subject: 'secrets', action: ['describeSecret', 'readValue'] }]
    await openPage(api)
    expect(screen.queryByRole('button', { name: 'New secret' })).not.toBeInTheDocument()
    const user = userEvent.setup()
    await user.click(screen.getByRole('button', { name: 'API_KEY' }))
    const sheet = await screen.findByRole('dialog')
    expect(within(sheet).queryByRole('button', { name: 'Delete' })).not.toBeInTheDocument()
    expect(within(sheet).getByRole('button', { name: 'Reveal' })).toBeInTheDocument()
  })

  it('reads a folder out of the address', async () => {
    const api = seeded()
    api.secrets.push({
      key: 'REPLICA_URL',
      comment: '',
      versions: ['r'],
      updatedAt: '2026-09-12T09:00:00.000Z',
      path: '/jellyfin/db',
    })
    renderApp(api, secretsPath('homelab', 'dev', 'jellyfin/db'))
    await screen.findByText('REPLICA_URL')
    expect(screen.queryByText('DB_PASSWORD')).not.toBeInTheDocument()
    expect(api.find('GET', listPath).at(-1)?.query.get('path')).toBe('/jellyfin/db')
  })
})
