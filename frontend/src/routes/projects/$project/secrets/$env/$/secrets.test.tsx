// @vitest-environment jsdom
import { describe, expect, it } from 'vitest';
import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { fakeApi, renderApp, renderAppInBrowser, secretsPath, settle } from '@/test/harness';
import type { FakeApi } from '@/test/harness';
import { overviewKey, overviewQueryOptions } from '@/lib/api';

const listPath = '/api/v1/projects/homelab/environments/dev/secrets';
const foldersPath = '/api/v1/projects/homelab/environments/dev/folders';

function seeded() {
  const api = fakeApi({ signedIn: true });
  const at = '2026-09-12T09:00:00.000Z';
  api.folders.push({ path: '/jellyfin', updatedAt: at }, { path: '/jellyfin/db', updatedAt: at });
  api.secrets.push(
    { key: 'DB_PASSWORD', comment: 'database', versions: ['hunter2', 'hunter3'], updatedAt: at },
    { key: 'API_KEY', comment: '', versions: ['k'], updatedAt: at },
    { key: 'TOKEN', comment: '', versions: ['t'], updatedAt: at },
    // Another environment of the same project: never listed beside the above.
    { key: 'PROD_ONLY', comment: '', versions: ['p'], updatedAt: at, env: 'prod' },
    // Inside a folder, so the root listing does not carry it either.
    { key: 'REPLICA_URL', comment: '', versions: ['r'], updatedAt: at, path: '/jellyfin/db' },
  );
  return api;
}

async function openPage(api: FakeApi, path = secretsPath()) {
  const app = renderApp(api, path);
  await screen.findByRole('navigation', { name: 'Folder path' });
  return app;
}

const folderPath = () => screen.getByRole('navigation', { name: 'Folder path' });

describe('secrets', () => {
  it('lists one folder of one environment, without values', async () => {
    const api = seeded();
    await openPage(api);
    expect(await screen.findByText('DB_PASSWORD')).toBeInTheDocument();
    expect(within(folderPath()).getByText('1 folder · 3 keys')).toBeInTheDocument();
    expect(screen.queryByText('PROD_ONLY')).not.toBeInTheDocument();
    expect(screen.queryByText('REPLICA_URL')).not.toBeInTheDocument();
    const listing = api.find('GET', listPath);
    expect(listing).toHaveLength(1);
    expect(listing[0].query.get('path')).toBe('/');
    expect(api.find('GET', foldersPath)[0].query.get('path')).toBe('/');
    expect(document.body.textContent).not.toContain('hunter');
  });

  it('shows the default error screen when the folder fails to load', async () => {
    const api = seeded();
    api.fails('GET', foldersPath, 403, 'permission_denied');
    renderApp(api, secretsPath());

    expect(await screen.findByRole('alert')).toHaveTextContent('You are not allowed to do that.');
    expect(screen.getByRole('button', { name: 'Try again' })).toBeInTheDocument();
  });

  it('names the project and the environment in the header', async () => {
    await openPage(seeded());
    const crumbs = screen.getByRole('navigation', { name: 'breadcrumb' });
    expect(within(crumbs).getByText('Homelab')).toBeInTheDocument();
    expect(within(crumbs).getByText('dev')).toBeInTheDocument();
  });

  it('lists folders above keys and walks into one, with Back to come out', async () => {
    const api = seeded();
    const app = await openPage(api);
    const rows = screen.getAllByRole('row').slice(1); // the header row is the first
    expect(within(rows[0]).getByText('jellyfin')).toBeInTheDocument();
    expect(within(rows[0]).getByText('1 folder')).toBeInTheDocument();
    expect(within(rows[1]).getByText('DB_PASSWORD')).toBeInTheDocument();

    const user = userEvent.setup();
    await user.click(screen.getByRole('link', { name: 'jellyfin' }));
    await waitFor(() =>
      expect(app.location().pathname).toBe('/projects/homelab/secrets/dev/jellyfin'),
    );
    await screen.findByText('db');
    // The path breadcrumb follows, and the listing asked for that folder.
    expect(within(folderPath()).getByRole('link', { name: 'Root folder' })).toBeInTheDocument();
    expect(api.find('GET', foldersPath).at(-1)?.query.get('path')).toBe('/jellyfin');
    expect(screen.queryByText('DB_PASSWORD')).not.toBeInTheDocument();

    app.router.history.back();
    await waitFor(() => expect(app.location().pathname).toBe('/projects/homelab/secrets/dev'));
    expect(await screen.findByText('DB_PASSWORD')).toBeInTheDocument();
  });

  it('switches environment and stays in the same folder', async () => {
    const api = seeded();
    const app = await openPage(api, secretsPath('homelab', 'dev', 'jellyfin'));
    const user = userEvent.setup();
    await user.click(screen.getByRole('link', { name: 'Staging' }));
    await waitFor(() =>
      expect(app.location().pathname).toBe('/projects/homelab/secrets/staging/jellyfin'),
    );
    expect(
      api
        .find('GET', '/api/v1/projects/homelab/environments/staging/secrets')
        .at(-1)
        ?.query.get('path'),
    ).toBe('/jellyfin');
  });

  it('filters the folder on the server, keeping what is on screen meanwhile', async () => {
    const api = seeded();
    await openPage(api);
    const user = userEvent.setup();
    await user.type(screen.getByPlaceholderText('Filter this folder'), 'API');
    await waitFor(() => expect(screen.queryByText('TOKEN')).not.toBeInTheDocument());
    expect(screen.getByText('API_KEY')).toBeInTheDocument();
    // The filter goes to the server, inside this folder, for both listings.
    const last = api.find('GET', listPath).at(-1);
    expect(last?.query.get('search')).toBe('API');
    expect(last?.query.get('path')).toBe('/');
    expect(api.find('GET', foldersPath).at(-1)?.query.get('search')).toBe('API');
  });

  it('creates a secret from the sheet', async () => {
    const api = seeded();
    await openPage(api);
    const user = userEvent.setup();
    await user.click(screen.getByRole('button', { name: 'Add secret' }));
    const sheet = await screen.findByRole('dialog');
    await user.type(within(sheet).getByLabelText(/^Key/), 'TZ');
    await user.click(within(sheet).getByLabelText(/^Value/));
    await user.keyboard('UTC');
    await user.type(within(sheet).getByLabelText(/^Comment/), 'timezone');
    await user.click(within(sheet).getByRole('button', { name: 'Create' }));

    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    const [put] = api.find('PUT', `${listPath}/TZ`);
    expect(put.body).toEqual({ value: 'UTC', comment: 'timezone' });
    await screen.findByText('TZ');
    expect(within(folderPath()).getByText('1 folder · 4 keys')).toBeInTheDocument();
  });

  it('shows what the server flagged and saves on the second try', async () => {
    const api = seeded();
    await openPage(api);
    const user = userEvent.setup();
    await user.click(screen.getByRole('button', { name: 'Add secret' }));
    const sheet = await screen.findByRole('dialog');
    await user.type(within(sheet).getByLabelText(/^Key/), 'DB:HOST');
    await user.click(within(sheet).getByLabelText(/^Value/));
    await user.keyboard('h');
    await user.click(within(sheet).getByRole('button', { name: 'Create' }));

    // Refused once: the findings are listed, nothing was written, and the
    // button now says what the next click does.
    expect(await within(sheet).findByText('A key cannot contain a colon.')).toBeInTheDocument();
    expect(within(sheet).getByText(/flagged this key/)).toBeInTheDocument();
    expect(api.secrets.some((s) => s.key === 'DB:HOST')).toBe(false);
    expect(api.find('PUT', `${listPath}/DB%3AHOST`)[0].body).toEqual({ value: 'h', comment: '' });

    await user.click(within(sheet).getByRole('button', { name: 'Save anyway' }));
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    const puts = api.find('PUT', `${listPath}/DB%3AHOST`);
    expect(puts).toHaveLength(2);
    expect(puts[1].body).toEqual({ value: 'h', comment: '', acknowledgeWarnings: true });
    await screen.findByText('DB:HOST');
  });

  it('forgets the acknowledgement when the key changes', async () => {
    const api = seeded();
    await openPage(api);
    const user = userEvent.setup();
    await user.click(screen.getByRole('button', { name: 'Add secret' }));
    const sheet = await screen.findByRole('dialog');
    await user.type(within(sheet).getByLabelText(/^Key/), 'DB:HOST');
    await user.click(within(sheet).getByLabelText(/^Value/));
    await user.keyboard('h');
    await user.click(within(sheet).getByRole('button', { name: 'Create' }));
    await within(sheet).findByRole('button', { name: 'Save anyway' });
    await user.type(within(sheet).getByLabelText(/^Key/), '2');
    expect(within(sheet).getByRole('button', { name: 'Create' })).toBeInTheDocument();
    expect(within(sheet).queryByText(/flagged this key/)).not.toBeInTheDocument();
  });

  it('rejects a malformed key before sending it', async () => {
    const api = seeded();
    await openPage(api);
    const user = userEvent.setup();
    await user.click(screen.getByRole('button', { name: 'Add secret' }));
    const sheet = await screen.findByRole('dialog');
    await user.type(within(sheet).getByLabelText(/^Key/), 'A*');
    expect(await within(sheet).findByText(/cannot contain \*/)).toBeInTheDocument();
    expect(within(sheet).getByRole('button', { name: 'Create' })).toBeDisabled();
  });

  it('loads a value only on reveal, and hides it again', async () => {
    const api = seeded();
    await openPage(api);
    const user = userEvent.setup();
    await user.click(screen.getByRole('button', { name: 'DB_PASSWORD' }));
    const sheet = await screen.findByRole('dialog');
    expect(api.find('GET', `${listPath}/DB_PASSWORD`)).toHaveLength(0);
    expect(within(sheet).getByLabelText(/^Value/)).toHaveValue('••••••••');

    await user.click(within(sheet).getByRole('button', { name: 'Reveal' }));
    await waitFor(() => expect(within(sheet).getByLabelText(/^Value/)).toHaveValue('hunter3'));
    expect(api.find('GET', `${listPath}/DB_PASSWORD`)).toHaveLength(1);
    await user.click(within(sheet).getByRole('button', { name: 'Hide' }));
    expect(within(sheet).getByLabelText(/^Value/)).toHaveValue('••••••••');
  });

  it('never asks for a value that is hidden from the caller', async () => {
    const api = seeded();
    api.secrets.push({
      key: 'DB_ROOT_PASSWORD',
      comment: 'the one nobody reads',
      versions: ['a', 'b'],
      updatedAt: '2026-09-12T09:00:00.000Z',
      updatedByName: 'Sam Whitfield',
      hidden: true,
    });
    await openPage(api);
    const row = (await screen.findByText('DB_ROOT_PASSWORD')).closest('tr')!;
    // A badge, not a mask: "you cannot see this" never reads as "not revealed yet".
    expect(within(row).getByText('Value hidden from you')).toBeInTheDocument();

    const user = userEvent.setup();
    await user.click(screen.getByRole('button', { name: 'DB_ROOT_PASSWORD' }));
    const sheet = await screen.findByRole('dialog');
    expect(within(sheet).getByText('Value hidden from you')).toBeInTheDocument();
    expect(within(sheet).queryByRole('button', { name: 'Reveal' })).not.toBeInTheDocument();
    expect(within(sheet).queryByRole('button', { name: 'Save' })).not.toBeInTheDocument();
    expect(api.find('GET', `${listPath}/DB_ROOT_PASSWORD`)).toHaveLength(0);
  });

  it('deletes through the confirm dialog', async () => {
    const api = seeded();
    await openPage(api);
    const user = userEvent.setup();
    await user.click(screen.getByRole('button', { name: 'API_KEY' }));
    const sheet = await screen.findByRole('dialog');
    await user.click(within(sheet).getByRole('button', { name: 'Delete' }));
    const confirm = await screen.findByRole('alertdialog');
    await user.click(within(confirm).getByRole('button', { name: 'Delete' }));
    await waitFor(() => expect(screen.queryByText('API_KEY')).not.toBeInTheDocument());
    expect(api.find('DELETE', `${listPath}/API_KEY`)).toHaveLength(1);
  });

  it("deletes a key from its row menu, through the panel's own confirmation", async () => {
    const api = seeded();
    await openPage(api);
    const user = userEvent.setup();
    await user.click(screen.getByRole('button', { name: 'Actions for API_KEY' }));
    const menu = await screen.findByRole('menu');
    // M2.1 gives a key's row Move and Delete; there is no Rename, since the
    // server has no route for one.
    expect(within(menu).queryByRole('menuitem', { name: 'Rename' })).not.toBeInTheDocument();
    await user.click(within(menu).getByRole('menuitem', { name: 'Delete' }));

    const confirm = await screen.findByRole('alertdialog');
    expect(confirm).toHaveTextContent('Delete API_KEY?');
    await user.click(within(confirm).getByRole('button', { name: 'Delete' }));
    await waitFor(() => expect(screen.queryByText('API_KEY')).not.toBeInTheDocument());
    expect(api.find('DELETE', `${listPath}/API_KEY`)).toHaveLength(1);
  });

  it('leaves Delete off a key the caller may not remove', async () => {
    const api = seeded();
    // May read, and may add a key, but never take one away.
    api.permissions = [
      { subject: 'secrets', action: ['describeSecret', 'readValue', 'create'] },
      { subject: 'secret-folders', action: ['read'] },
    ];
    await openPage(api);
    // No rule offers anything in a key's menu, so there is no menu at all.
    expect(screen.queryByRole('button', { name: 'Actions for API_KEY' })).not.toBeInTheDocument();
  });

  it('invalidates the overview grid on save and on delete', async () => {
    const api = seeded();
    const app = await openPage(api);
    const user = userEvent.setup();

    // As if the overview grid had already been fetched (another tab, or an
    // earlier visit): a write here should leave that cache stale. Priming
    // and reading it back need the query's own exact key; invalidating (as
    // the page's mutations do) matches on the shared prefix, `overviewKey`.
    const overview = overviewQueryOptions('homelab');
    await app.queryClient.ensureQueryData(overview);
    expect(app.queryClient.getQueryState(overview.queryKey)?.isInvalidated).toBe(false);

    await user.click(screen.getByRole('button', { name: 'API_KEY' }));
    const editSheet = await screen.findByRole('dialog');
    await user.type(within(editSheet).getByLabelText(/^Comment/), 'looked up');
    await user.click(within(editSheet).getByRole('button', { name: 'Save' }));
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    expect(app.queryClient.getQueryState(overview.queryKey)?.isInvalidated).toBe(true);

    // Prime it again, then check a delete invalidates it too.
    await app.queryClient.refetchQueries({ queryKey: overviewKey('homelab') });
    expect(app.queryClient.getQueryState(overview.queryKey)?.isInvalidated).toBe(false);

    await user.click(screen.getByRole('button', { name: 'TOKEN' }));
    const deleteSheet = await screen.findByRole('dialog');
    await user.click(within(deleteSheet).getByRole('button', { name: 'Delete' }));
    const confirm = await screen.findByRole('alertdialog');
    await user.click(within(confirm).getByRole('button', { name: 'Delete' }));
    await waitFor(() => expect(screen.queryByText('TOKEN')).not.toBeInTheDocument());
    expect(app.queryClient.getQueryState(overview.queryKey)?.isInvalidated).toBe(true);
  });

  it('creates a folder in the folder being looked at', async () => {
    const api = seeded();
    await openPage(api, secretsPath('homelab', 'dev', 'jellyfin'));
    const user = userEvent.setup();
    await user.click(screen.getByRole('button', { name: 'New folder' }));
    const dialog = await screen.findByRole('dialog');
    await user.type(within(dialog).getByLabelText(/^Name/), 'plugins');
    await user.click(within(dialog).getByRole('button', { name: 'Create folder' }));

    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    const [post] = api.find('POST', foldersPath);
    expect(post.body).toEqual({ path: '/jellyfin', name: 'plugins', description: '' });
    expect(await screen.findByText('plugins')).toBeInTheDocument();
  });

  it('renames a folder from its row menu', async () => {
    const api = seeded();
    await openPage(api);
    const user = userEvent.setup();
    await user.click(screen.getByRole('button', { name: 'Actions for the folder jellyfin' }));
    await user.click(await screen.findByRole('menuitem', { name: 'Rename' }));
    const dialog = await screen.findByRole('dialog');
    const name = within(dialog).getByLabelText(/^Name/);
    await user.clear(name);
    await user.type(name, 'media');
    await user.click(within(dialog).getByRole('button', { name: 'Save' }));

    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    const [patch] = api.find('PATCH', `${foldersPath}/f-homelab-dev-%2Fjellyfin`);
    expect(patch.body).toEqual({ name: 'media', description: '' });
    expect(await screen.findByText('media')).toBeInTheDocument();
  });

  it('moves a folder to another parent', async () => {
    const api = seeded();
    api.folders.push({ path: '/media' });
    await openPage(api);
    const user = userEvent.setup();
    await user.click(screen.getByRole('button', { name: 'Actions for the folder jellyfin' }));
    await user.click(await screen.findByRole('menuitem', { name: 'Move' }));
    const dialog = await screen.findByRole('dialog');
    const destination = within(dialog).getByLabelText(/^Destination folder/);
    // It opens on the folder's own parent, the root here, which is a destination.
    expect(destination).toHaveValue('/');
    expect(within(dialog).getByRole('button', { name: 'Move' })).toBeEnabled();
    await user.clear(destination);
    await user.type(destination, '/media');
    await user.click(within(dialog).getByRole('button', { name: 'Move' }));

    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    expect(api.find('PATCH', `${foldersPath}/f-homelab-dev-%2Fjellyfin`)[0].body).toEqual({
      parentPath: '/media',
    });
    // The folder and everything under it moved with it.
    expect(api.folders.map((f) => f.path).sort()).toEqual([
      '/media',
      '/media/jellyfin',
      '/media/jellyfin/db',
    ]);
  });

  it('refuses to move a folder inside itself, before sending it', async () => {
    const api = seeded();
    await openPage(api);
    const user = userEvent.setup();
    await user.click(screen.getByRole('button', { name: 'Actions for the folder jellyfin' }));
    await user.click(await screen.findByRole('menuitem', { name: 'Move' }));
    const dialog = await screen.findByRole('dialog');
    const destination = within(dialog).getByLabelText(/^Destination folder/);
    await user.clear(destination);
    await user.type(destination, '/jellyfin/db');
    expect(
      await within(dialog).findByText('A folder cannot move inside itself.'),
    ).toBeInTheDocument();
    expect(within(dialog).getByRole('button', { name: 'Move' })).toBeDisabled();
    expect(api.find('PATCH', `${foldersPath}/f-homelab-dev-%2Fjellyfin`)).toHaveLength(0);
  });

  it('says what a folder holds before deleting it, and takes the subtree', async () => {
    const api = seeded();
    await openPage(api);
    const user = userEvent.setup();
    await user.click(screen.getByRole('button', { name: 'Actions for the folder jellyfin' }));
    await user.click(await screen.findByRole('menuitem', { name: 'Delete' }));
    const confirm = await screen.findByRole('alertdialog');
    expect(within(confirm).getByText(/1 folder/)).toBeInTheDocument();
    await user.click(within(confirm).getByRole('button', { name: 'Delete' }));

    await waitFor(() => expect(screen.queryByText('jellyfin')).not.toBeInTheDocument());
    const [del] = api.find('DELETE', `${foldersPath}/f-homelab-dev-%2Fjellyfin`);
    expect(del.query.get('recursive')).toBe('true');
    expect(api.folders).toEqual([]);
    expect(api.secrets.some((s) => s.key === 'REPLICA_URL')).toBe(false);
  });

  it('moves one key into another folder', async () => {
    const api = seeded();
    await openPage(api);
    const user = userEvent.setup();
    await user.click(screen.getByRole('button', { name: 'Actions for API_KEY' }));
    await user.click(await screen.findByRole('menuitem', { name: 'Move' }));
    const dialog = await screen.findByRole('dialog');
    const destination = within(dialog).getByLabelText(/^Destination folder/);
    await user.clear(destination);
    await user.type(destination, '/jellyfin');
    await user.click(within(dialog).getByRole('button', { name: 'Move' }));

    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    expect(api.find('POST', `${listPath}:move`)[0].body).toEqual({
      from: '/',
      to: '/jellyfin',
      keys: ['API_KEY'],
    });
    await waitFor(() => expect(screen.queryByText('API_KEY')).not.toBeInTheDocument());
  });

  it('leaves out the controls the caller has no rule for', async () => {
    const api = seeded();
    // A viewer of this environment: they may see the keys and read them, and
    // may neither add nor remove one, nor touch a folder.
    api.permissions = [
      { subject: 'secrets', action: ['describeSecret', 'readValue'] },
      { subject: 'secret-folders', action: ['read'] },
    ];
    await openPage(api);
    expect(screen.queryByRole('button', { name: 'Add secret' })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'New folder' })).not.toBeInTheDocument();
    expect(
      screen.queryByRole('button', { name: 'Actions for the folder jellyfin' }),
    ).not.toBeInTheDocument();
    const user = userEvent.setup();
    await user.click(screen.getByRole('button', { name: 'API_KEY' }));
    const sheet = await screen.findByRole('dialog');
    expect(within(sheet).queryByRole('button', { name: 'Delete' })).not.toBeInTheDocument();
    expect(within(sheet).getByRole('button', { name: 'Reveal' })).toBeInTheDocument();
  });

  it('offers New folder only where the caller may create one', async () => {
    const api = seeded();
    // Allowed to make folders under /jellyfin, and nowhere else.
    api.permissions = [
      { subject: 'secrets', action: ['describeSecret', 'readValue'] },
      { subject: 'secret-folders', action: ['read'] },
      {
        subject: 'secret-folders',
        action: ['create'],
        conditions: { secretPath: { $glob: '/jellyfin/**' } },
      },
    ];
    await openPage(api);
    expect(screen.queryByRole('button', { name: 'New folder' })).not.toBeInTheDocument();
    await openPage(api, secretsPath('homelab', 'dev', 'jellyfin'));
    expect(await screen.findByRole('button', { name: 'New folder' })).toBeInTheDocument();
  });

  it('reads a folder out of the address', async () => {
    const api = seeded();
    await openPage(api, secretsPath('homelab', 'dev', 'jellyfin/db'));
    await screen.findByText('REPLICA_URL');
    expect(screen.queryByText('DB_PASSWORD')).not.toBeInTheDocument();
    expect(api.find('GET', listPath).at(-1)?.query.get('path')).toBe('/jellyfin/db');
  });

  // The overview grid links here with `?key=`, so a check or a Missing button
  // there lands on the key itself rather than just the right folder.
  it('opens an existing key straight away when the address names it', async () => {
    const api = seeded();
    renderApp(api, `${secretsPath()}?key=DB_PASSWORD`);
    const sheet = await screen.findByRole('dialog');
    expect(within(sheet).getByRole('heading', { name: 'DB_PASSWORD' })).toBeInTheDocument();
    expect(api.find('GET', `${listPath}/DB_PASSWORD`)).toHaveLength(0);
  });

  it('prefills the new-secret panel when the address names a key that is not here', async () => {
    const api = seeded();
    renderApp(api, `${secretsPath()}?key=NEW_KEY`);
    const sheet = await screen.findByRole('dialog');
    expect(within(sheet).getByLabelText(/^Key/)).toHaveValue('NEW_KEY');
    expect(within(sheet).getByRole('button', { name: 'Create' })).toBeInTheDocument();
  });

  // The address follows the panel, so a reload or a Back never reopens a key
  // that was closed, or the one that was open before this one.
  it('writes the open key into the address and takes it out again', async () => {
    const api = seeded();
    const app = await openPage(api);
    const user = userEvent.setup();

    await user.click(screen.getByRole('button', { name: 'DB_PASSWORD' }));
    await screen.findByRole('dialog');
    await waitFor(() => expect(app.location().search).toEqual({ key: 'DB_PASSWORD' }));

    await user.keyboard('{Escape}');
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    await waitFor(() => expect(app.location().search).toEqual({}));

    // The next key names itself rather than leaving the first one behind.
    await user.click(screen.getByRole('button', { name: 'API_KEY' }));
    await screen.findByRole('dialog');
    await waitFor(() => expect(app.location().search).toEqual({ key: 'API_KEY' }));
  });

  it('takes the key out of the address when the new-secret panel is opened instead', async () => {
    const api = seeded();
    const app = renderApp(api, `${secretsPath()}?key=DB_PASSWORD`);
    await screen.findByRole('dialog');
    const user = userEvent.setup();
    await user.keyboard('{Escape}');
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());

    await user.click(screen.getByRole('button', { name: 'Add secret' }));
    const sheet = await screen.findByRole('dialog');
    expect(within(sheet).getByLabelText(/^Key/)).toHaveValue('');
    expect(app.location().search).toEqual({});
  });

  // This route reads and rewrites the URL, so it needs a browser history as
  // well as the memory one: only there does the router re-match what the
  // rewrite did, exactly as a browser does.
  it('rewrites the real address through the router, not around it', async () => {
    const api = seeded();
    const app = renderAppInBrowser(api, `${secretsPath()}?key=API_KEY`);
    await screen.findByRole('dialog');
    expect(window.location.search).toBe('?key=API_KEY');

    const user = userEvent.setup();
    await user.keyboard('{Escape}');
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    // The address is clean and the router still matches this page: a raw
    // history rewrite would have sent it off to sign in instead.
    await waitFor(() => expect(window.location.search).toBe(''));
    expect(window.location.pathname).toBe(secretsPath());
    expect(app.location().pathname).toBe(secretsPath());
    expect(screen.getByText('API_KEY')).toBeInTheDocument();

    // And opening one again puts it back, with the panel on that key.
    await user.click(screen.getByRole('button', { name: 'DB_PASSWORD' }));
    await screen.findByRole('dialog');
    await waitFor(() => expect(window.location.search).toBe('?key=DB_PASSWORD'));
  });

  // A render, effect or focus loop in the page or in the sheet would leave the
  // tree committing forever: the panel would be on screen but the tab would be
  // spinning, which no other assertion here notices. Counting commits does.
  it('opens the panel in a handful of commits and then stays quiet', async () => {
    const api = seeded();
    const app = await openPage(api);
    await settle();
    const before = app.commits();

    const user = userEvent.setup();
    await user.click(screen.getByRole('button', { name: 'DB_PASSWORD' }));
    await screen.findByRole('dialog');
    await settle();
    const opened = app.commits();
    expect(opened - before).toBeLessThan(30);

    // Nothing is waiting to run: an open panel costs no further commits.
    await settle(150);
    expect(app.commits()).toBe(opened);
  });
});
