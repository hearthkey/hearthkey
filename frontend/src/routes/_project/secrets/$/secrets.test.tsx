// @vitest-environment jsdom
import { afterEach, describe, expect, it } from 'vitest';
import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import {
  addressParams,
  adminPermissions,
  choosePageSize,
  expectBadCursorDropped,
  expectPagingByAddress,
  expectSearchReplaces,
  fakeApi,
  pagesControl,
  renderApp,
  renderAppInBrowser,
  secretsPath,
  settle,
  storedText,
} from '@/test/harness';
import type { FakeApi } from '@/test/harness';
import { overviewKey, overviewQueryOptions } from '@/lib/api';

const api1 = '/api/v1/projects/homelab';
const envSecrets = (env: string) => `${api1}/environments/${env}/secrets`;
const devSecrets = envSecrets('dev');
const foldersPath = `${api1}/folders`;
const overviewUrl = `${api1}/secrets:overview`;

const at = '2026-09-12T09:00:00.000Z';

function seeded() {
  const api = fakeApi({ signedIn: true });
  api.folders.push({ path: '/jellyfin', updatedAt: at }, { path: '/jellyfin/db', updatedAt: at });
  api.secrets.push(
    { key: 'DB_PASSWORD', comment: 'database', versions: ['hunter2', 'hunter3'], updatedAt: at },
    { key: 'DB_PASSWORD', comment: '', versions: ['prod-pw'], updatedAt: at, env: 'prod' },
    { key: 'API_KEY', comment: '', versions: ['k'], updatedAt: at },
    { key: 'TOKEN', comment: '', versions: ['t'], updatedAt: at },
    { key: 'PROD_ONLY', comment: '', versions: ['p'], updatedAt: at, env: 'prod' },
    // Inside folders, so the root's key rows do not carry them.
    { key: 'MEDIA_KEY', comment: '', versions: ['m'], updatedAt: at, path: '/jellyfin' },
    {
      key: 'MEDIA_KEY',
      comment: '',
      versions: ['m2'],
      updatedAt: at,
      path: '/jellyfin',
      env: 'staging',
    },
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

/**
 * The column headings' text, the name column and the action column included;
 * read even while an open panel hides the table from assistive technology.
 */
const columns = () =>
  within(screen.getAllByRole('table', { hidden: true })[0])
    .getAllByRole('columnheader', { hidden: true })
    .filter((h) => !h.closest('td'))
    .map((h) => h.textContent ?? '');

/** One row's cell under one environment's column. */
function cell(rowText: string, envName: string) {
  const row = screen.getByText(rowText).closest('tr')!;
  const index = columns().findIndex((c) => c.startsWith(envName));
  expect(index).toBeGreaterThan(0);
  return within(row).getAllByRole('cell')[index];
}

/** An expanded key's own table, one row per environment shown. */
const details = (key: string) =>
  screen.queryByRole('table', { name: `${key} in each environment` });

/** The environment each row of an expanded key's table names. */
const envNames = (table: HTMLElement) =>
  within(table)
    .getAllByRole('row')
    .slice(1)
    .map((r) => r.querySelector('td')?.textContent);

/** An expanded key's row for one environment, in whichever key's table is open. */
const envRow = (envName: string) =>
  screen
    .getAllByRole('table')
    .slice(1)
    .flatMap((t) => within(t).getAllByRole('row'))
    .find((r) => r.querySelector('td')?.textContent === envName);

/** Opens a key into its rows per environment. */
async function expand(user: ReturnType<typeof userEvent.setup>, key: string) {
  await user.click(screen.getByRole('button', { name: `${key} in each environment` }));
}

/** Ticks or unticks each environment named in the filter. */
/** The environments a new secret's panel has chosen, as its chips name them. */
const chips = (sheet: HTMLElement) =>
  Array.from(sheet.querySelectorAll('[data-slot="combobox-chip"]')).map((c) => c.textContent);

async function chooseEnvironments(user: ReturnType<typeof userEvent.setup>, ...names: string[]) {
  await user.click(screen.getByRole('combobox', { name: 'Environments' }));
  for (const name of names) await user.click(await screen.findByRole('option', { name }));
  await user.keyboard('{Escape}');
}

// The rows-per-page choice is stored for the browser; no test inherits one.
afterEach(() => localStorage.clear());

describe('secrets', () => {
  it('shows every environment as a column by default, without values', async () => {
    const api = seeded();
    const app = await openPage(api);
    expect(await screen.findByText('DB_PASSWORD')).toBeInTheDocument();
    expect(columns().slice(1, 4)).toEqual(['Development', 'Staging', 'Production']);
    expect(app.location().search).toEqual({ project: 'homelab' });
    // Folders first, then keys held in any environment.
    const rows = screen.getAllByRole('row').slice(1);
    expect(within(rows[0]).getByText('jellyfin')).toBeInTheDocument();
    expect(rows.slice(1).map((r) => r.querySelector('td')?.textContent)).toEqual([
      'API_KEY',
      'DB_PASSWORD',
      'PROD_ONLY',
      'TOKEN',
    ]);
    expect(within(folderPath()).getByText('1 folder · 4 keys')).toBeInTheDocument();
    expect(screen.queryByText('REPLICA_URL')).not.toBeInTheDocument();
    // One overview and one folder listing, both of the root; no secret listing.
    expect(api.find('GET', overviewUrl)[0].query.get('path')).toBe('/');
    expect(api.find('GET', foldersPath)[0].query.get('path')).toBe('/');
    expect(api.find('GET', devSecrets)).toHaveLength(0);
    expect(document.body.textContent).not.toContain('hunter');
  });

  it('marks each key present, missing or out of reach per environment, in words and names', async () => {
    const api = seeded();
    await openPage(api);
    expect(
      within(cell('DB_PASSWORD', 'Development')).getByRole('button', {
        name: 'Open DB_PASSWORD in Development',
      }),
    ).toBeInTheDocument();
    expect(
      within(cell('DB_PASSWORD', 'Staging')).getByRole('button', {
        name: 'Add DB_PASSWORD to Staging',
      }),
    ).toHaveTextContent('Add');
    expect(
      within(cell('PROD_ONLY', 'Production')).getByRole('button', {
        name: 'Open PROD_ONLY in Production',
      }),
    ).toBeInTheDocument();
  });

  it('shows the default error screen when the folder fails to load', async () => {
    const api = seeded();
    api.fails('GET', overviewUrl, 403, 'permission_denied');
    renderApp(api, secretsPath());

    expect(await screen.findByRole('alert')).toHaveTextContent('You are not allowed to do that.');
    expect(screen.getByRole('button', { name: 'Try again' })).toBeInTheDocument();
  });

  it('keeps the table when the folder listing beside it fails', async () => {
    // The rows, their ids and their menus are the overview's; the listing only
    // adds how many folders each folder holds.
    const api = seeded();
    api.fails('GET', foldersPath, 500, 'internal');
    await openPage(api);
    expect(screen.getByRole('link', { name: 'jellyfin' })).toBeInTheDocument();
    expect(screen.getByText('API_KEY')).toBeInTheDocument();
  });

  it('names the project and the folder in the header, and no environment', async () => {
    await openPage(seeded(), secretsPath('homelab', 'jellyfin'));
    const crumbs = screen.getByRole('navigation', { name: 'breadcrumb' });
    expect(within(crumbs).getByText('Homelab')).toBeInTheDocument();
    expect(within(crumbs).getByText('Secrets')).toBeInTheDocument();
    expect(within(crumbs).getByText('/jellyfin')).toBeInTheDocument();
    expect(within(crumbs).queryByText('dev')).not.toBeInTheDocument();
  });

  it('narrows the columns with the filter, and the address carries it', async () => {
    const api = seeded();
    const app = await openPage(api);
    const user = userEvent.setup();
    const filter = screen.getByRole('combobox', { name: 'Environments' });
    expect(filter).toHaveTextContent('All environments');

    // Every environment starts ticked; unticking one leaves the other two.
    await chooseEnvironments(user, 'Staging');
    await waitFor(() =>
      expect(app.location().search).toEqual({ project: 'homelab', env: ['dev', 'prod'] }),
    );
    expect(columns().slice(1, 3)).toEqual(['Development', 'Production']);
    expect(columns()).not.toContain('Staging');
    expect(filter).toHaveTextContent('2 environments');

    // Down to production alone, the keys it does not hold leave the table.
    await chooseEnvironments(user, 'Development');
    await waitFor(() =>
      expect(app.location().search).toEqual({ project: 'homelab', env: ['prod'] }),
    );
    expect(filter).toHaveTextContent('Production');
    expect(screen.getByText('PROD_ONLY')).toBeInTheDocument();
    expect(screen.queryByText('API_KEY')).not.toBeInTheDocument();
    expect(within(folderPath()).getByText('1 folder · 2 keys')).toBeInTheDocument();

    // The last one ticked stays ticked.
    await chooseEnvironments(user, 'Production');
    expect(app.location().search).toEqual({ project: 'homelab', env: ['prod'] });
    expect(filter).toHaveTextContent('Production');

    // Every one ticked again, the address says nothing.
    await chooseEnvironments(user, 'Staging', 'Development');
    await waitFor(() => expect(app.location().search).toEqual({ project: 'homelab' }));
    expect(filter).toHaveTextContent('All environments');
    expect(columns().slice(1, 4)).toEqual(['Development', 'Staging', 'Production']);
  });

  it('reads the filter out of the address, ignoring environments the project lacks', async () => {
    const api = seeded();
    await openPage(api, `${secretsPath()}&env=${encodeURIComponent('["staging","qa"]')}`);
    await screen.findByText('jellyfin');
    expect(columns().slice(1, -1)).toEqual(['Staging']);
    expect(screen.getByRole('combobox', { name: 'Environments' })).toHaveTextContent('Staging');
    // Staging holds no key at the root.
    expect(screen.queryByText('DB_PASSWORD')).not.toBeInTheDocument();
  });

  it('marks an environment the caller cannot see into, and never calls its cells missing', async () => {
    const api = seeded();
    api.permissions = [
      ...adminPermissions,
      {
        subject: 'secrets',
        action: ['describeSecret'],
        inverted: true,
        conditions: { environment: 'prod' },
      },
    ];
    await openPage(api);
    const heading = screen
      .getAllByRole('columnheader')
      .find((h) => h.textContent?.startsWith('Production'))!;
    expect(within(heading).getByText('No access to Production')).toBeInTheDocument();
    expect(within(cell('DB_PASSWORD', 'Production')).getByText('No access')).toBeInTheDocument();
    expect(within(cell('DB_PASSWORD', 'Production')).queryByRole('button')).toBeNull();
    expect(within(cell('jellyfin', 'Production')).getByText('No access')).toBeInTheDocument();
    // What only production held is out of sight altogether.
    expect(screen.queryByText('PROD_ONLY')).not.toBeInTheDocument();
  });

  it('counts each folder’s keys per environment, 0 where it holds none', async () => {
    await openPage(seeded());
    expect(cell('jellyfin', 'Development')).toHaveTextContent('1 key');
    expect(cell('jellyfin', 'Staging')).toHaveTextContent('1 key');
    expect(cell('jellyfin', 'Production')).toHaveTextContent('0 keys');
    const row = screen.getByText('jellyfin').closest('tr')!;
    expect(within(row).getByText('1 folder')).toBeInTheDocument();
  });

  it('walks into a folder keeping the filter, with Back to come out', async () => {
    const api = seeded();
    const app = await openPage(api, `${secretsPath()}&env=${encodeURIComponent('["staging"]')}`);
    const user = userEvent.setup();
    await user.click(await screen.findByRole('link', { name: 'jellyfin' }));
    await waitFor(() => expect(app.location().pathname).toBe('/secrets/jellyfin'));
    expect(app.location().search).toEqual({ project: 'homelab', env: ['staging'] });
    await screen.findByText('MEDIA_KEY');
    expect(columns().slice(1, -1)).toEqual(['Staging']);
    expect(api.find('GET', overviewUrl).at(-1)?.query.get('path')).toBe('/jellyfin');
    expect(api.find('GET', foldersPath).at(-1)?.query.get('path')).toBe('/jellyfin');

    // The path's own links keep it too.
    await user.click(within(folderPath()).getByRole('link', { name: 'Root folder' }));
    await waitFor(() => expect(app.location().pathname).toBe('/secrets'));
    expect(app.location().search).toEqual({ project: 'homelab', env: ['staging'] });

    app.router.history.back();
    await waitFor(() => expect(app.location().pathname).toBe('/secrets/jellyfin'));
  });

  it('filters the rows on screen by name, and starts over in another folder', async () => {
    const api = seeded();
    await openPage(api);
    const overviews = api.find('GET', overviewUrl).length;
    const user = userEvent.setup();
    const box = screen.getByRole('searchbox', { name: 'Filter this folder' });
    await user.type(box, 'api');
    await waitFor(() => expect(screen.queryByText('TOKEN')).not.toBeInTheDocument());
    expect(screen.getByText('API_KEY')).toBeInTheDocument();
    expect(screen.queryByText('jellyfin')).not.toBeInTheDocument();
    // The server narrows the folder, once the typing has settled.
    const asked = api.find('GET', overviewUrl).slice(overviews);
    expect(asked.at(-1)!.query.get('search')).toBe('api');
    expect(asked.at(-1)!.query.get('path')).toBe('/');

    await user.clear(box);
    await user.type(box, 'nothing-like-it');
    expect(await screen.findByText('No key matches.')).toBeInTheDocument();

    await user.clear(box);
    await user.type(box, 'jelly');
    await user.click(await screen.findByRole('link', { name: 'jellyfin' }));
    await screen.findByText('MEDIA_KEY');
    expect(screen.getByRole('searchbox', { name: 'Filter this folder' })).toHaveValue('');
  });

  it('says a folder is empty, rather than that nothing matches', async () => {
    const api = seeded();
    api.folders.push({ path: '/empty' });
    await openPage(api, secretsPath('homelab', 'empty'));
    expect(await screen.findByText('No secrets yet.')).toBeInTheDocument();
  });

  it('opens a project with no environments on its empty root folder', async () => {
    const api = fakeApi({
      signedIn: true,
      projects: [
        {
          id: 'p9',
          name: 'Fresh',
          slug: 'fresh',
          description: '',
          roles: ['admin'],
          environments: [],
        },
      ],
    });
    renderApp(api, secretsPath('fresh'));
    expect(await screen.findByText('No secrets yet.')).toBeInTheDocument();
    // Nowhere to put a key yet, so nothing offers to.
    expect(screen.queryByRole('button', { name: 'Add secret' })).not.toBeInTheDocument();
  });

  it('opens a present key in the environment whose cell was clicked', async () => {
    const api = seeded();
    const app = await openPage(api);
    const user = userEvent.setup();
    await user.click(screen.getByRole('button', { name: 'Open DB_PASSWORD in Production' }));
    const sheet = await screen.findByRole('dialog');
    expect(within(sheet).getByRole('heading', { name: 'DB_PASSWORD' })).toBeInTheDocument();
    expect(within(sheet).getByText('Production')).toBeInTheDocument();
    await waitFor(() =>
      expect(app.location().search).toEqual({
        project: 'homelab',
        key: 'DB_PASSWORD',
        keyEnv: 'prod',
      }),
    );
    // The listing of that environment describes it; the value waits for a reveal.
    expect(api.find('GET', envSecrets('prod'))).toHaveLength(1);
    expect(api.find('GET', `${envSecrets('prod')}/DB_PASSWORD`)).toHaveLength(0);

    await user.click(within(sheet).getByRole('button', { name: 'Reveal' }));
    await waitFor(() => expect(within(sheet).getByLabelText(/^Value/)).toHaveValue('prod-pw'));
    expect(api.find('GET', `${devSecrets}/DB_PASSWORD`)).toHaveLength(0);
  });

  it('loads a value only on reveal, hides it again, and keeps it out of every cache', async () => {
    const api = seeded();
    const app = await openPage(api);
    const user = userEvent.setup();
    await user.click(screen.getByRole('button', { name: 'Open DB_PASSWORD in Development' }));
    const sheet = await screen.findByRole('dialog');
    expect(within(sheet).getByLabelText(/^Value/)).toHaveValue('••••••••');

    await user.click(within(sheet).getByRole('button', { name: 'Reveal' }));
    await waitFor(() => expect(within(sheet).getByLabelText(/^Value/)).toHaveValue('hunter3'));
    expect(api.find('GET', `${devSecrets}/DB_PASSWORD`)).toHaveLength(1);
    await user.click(within(sheet).getByRole('button', { name: 'Hide' }));
    expect(within(sheet).getByLabelText(/^Value/)).toHaveValue('••••••••');

    const cached = JSON.stringify(
      app.queryClient
        .getQueryCache()
        .getAll()
        .map((q) => q.state.data),
    );
    expect(cached).not.toContain('hunter');
    expect(storedText()).not.toContain('hunter');
    expect(JSON.stringify(app.location())).not.toContain('hunter');
  });

  it('never asks for a value that is hidden from the caller', async () => {
    const api = seeded();
    api.secrets.push({
      key: 'DB_ROOT_PASSWORD',
      comment: 'the one nobody reads',
      versions: ['a', 'b'],
      updatedAt: at,
      updatedByName: 'Sam Whitfield',
      hidden: true,
    });
    await openPage(api);
    const user = userEvent.setup();
    await user.click(
      await screen.findByRole('button', { name: 'Open DB_ROOT_PASSWORD in Development' }),
    );
    const sheet = await screen.findByRole('dialog');
    // A badge, not a mask: "you cannot see this" never reads as "not revealed yet".
    expect(await within(sheet).findByText('Value hidden from you')).toBeInTheDocument();
    expect(within(sheet).queryByRole('button', { name: 'Reveal' })).not.toBeInTheDocument();
    expect(within(sheet).queryByRole('button', { name: 'Save' })).not.toBeInTheDocument();
    expect(api.find('GET', `${devSecrets}/DB_ROOT_PASSWORD`)).toHaveLength(0);
  });

  it('copies a key from its row', async () => {
    await openPage(seeded());
    const user = userEvent.setup();
    await user.click(screen.getByRole('button', { name: 'Copy the key DB_PASSWORD' }));
    expect(await navigator.clipboard.readText()).toBe('DB_PASSWORD');
  });

  it('copies the value of the environment whose cell it sits in, and keeps it out of every cache', async () => {
    const api = seeded();
    const app = await openPage(api);
    const user = userEvent.setup();
    await user.click(
      screen.getByRole('button', { name: 'Copy the value of DB_PASSWORD in Production' }),
    );
    await waitFor(async () => expect(await navigator.clipboard.readText()).toBe('prod-pw'));
    expect(api.find('GET', `${envSecrets('prod')}/DB_PASSWORD`)).toHaveLength(1);
    expect(api.find('GET', `${devSecrets}/DB_PASSWORD`)).toHaveLength(0);
    expect(await screen.findByRole('button', { name: 'Copied' })).toBeInTheDocument();

    const cached = JSON.stringify(
      app.queryClient
        .getQueryCache()
        .getAll()
        .map((q) => q.state.data),
    );
    expect(cached).not.toContain('prod-pw');
    expect(storedText()).not.toContain('prod-pw');
    expect(JSON.stringify(app.location())).not.toContain('prod-pw');
  });

  it('offers a value to copy only where the key is there and the caller may read it', async () => {
    const api = seeded();
    api.permissions = [
      ...adminPermissions,
      {
        subject: 'secrets',
        inverted: true,
        action: ['readValue'],
        conditions: { secretName: 'TOKEN' },
      },
    ];
    await openPage(api);
    // Missing in Development, and a value the rules forbid: no button either way.
    expect(
      within(cell('PROD_ONLY', 'Development')).queryByRole('button', { name: /^Copy the value/ }),
    ).not.toBeInTheDocument();
    expect(
      screen.queryByRole('button', { name: /^Copy the value of TOKEN/ }),
    ).not.toBeInTheDocument();
    // The key itself can still be copied.
    expect(screen.getByRole('button', { name: 'Copy the key TOKEN' })).toBeInTheDocument();
    expect(
      screen.getByRole('button', { name: 'Copy the value of API_KEY in Development' }),
    ).toBeInTheDocument();
  });

  it('says so when a value could not be copied', async () => {
    const api = seeded();
    await openPage(api);
    api.fails('GET', `${devSecrets}/API_KEY`, 500);
    const user = userEvent.setup();
    await user.click(
      screen.getByRole('button', { name: 'Copy the value of API_KEY in Development' }),
    );
    expect(
      await screen.findByRole('button', {
        name: 'Could not copy the value of API_KEY in Development',
      }),
    ).toBeInTheDocument();
  });

  it('opens a key into a row per environment, and closes it again', async () => {
    await openPage(seeded());
    const user = userEvent.setup();
    const toggle = screen.getByRole('button', { name: 'DB_PASSWORD in each environment' });
    expect(toggle).toHaveAttribute('aria-expanded', 'false');
    expect(details('DB_PASSWORD')).toBeNull();

    await expand(user, 'DB_PASSWORD');
    expect(toggle).toHaveAttribute('aria-expanded', 'true');
    const table = details('DB_PASSWORD')!;
    expect(toggle).toHaveAttribute('aria-controls', table.id);
    // Its own headings, right under its key, and the page's columns untouched.
    expect(
      within(table)
        .getAllByRole('columnheader')
        .map((h) => h.textContent),
    ).toEqual(['Environment', 'Value', 'Actions']);
    expect(screen.getByText('DB_PASSWORD').closest('tr')!.nextElementSibling).toContainElement(
      table,
    );
    expect(envNames(table)).toEqual(['Development', 'Staging', 'Production']);
    expect(within(envRow('Development')!).getByText('Value not revealed')).toBeInTheDocument();
    expect(within(envRow('Staging')!).getByText('Missing')).toBeInTheDocument();

    // A click on the row itself toggles it too.
    await user.click(screen.getByText('DB_PASSWORD'));
    expect(toggle).toHaveAttribute('aria-expanded', 'false');
    expect(details('DB_PASSWORD')).toBeNull();
  });

  it('shows a row only for each environment shown', async () => {
    await openPage(seeded());
    const user = userEvent.setup();
    await chooseEnvironments(user, 'Development', 'Staging');
    await waitFor(() => expect(columns().slice(1, -1)).toEqual(['Production']));
    await expand(user, 'DB_PASSWORD');
    expect(envNames(details('DB_PASSWORD')!)).toEqual(['Production']);
    expect(columns().slice(1, -1)).toEqual(['Production']);
  });

  it('reveals one environment’s value in its row, hides it, and keeps it out of every cache', async () => {
    const api = seeded();
    const app = await openPage(api);
    const user = userEvent.setup();
    await expand(user, 'DB_PASSWORD');
    // Nothing is fetched by opening the key.
    expect(api.find('GET', `${devSecrets}/DB_PASSWORD`)).toHaveLength(0);

    await user.click(
      screen.getByRole('button', { name: 'Reveal the value of DB_PASSWORD in Development' }),
    );
    expect(await within(envRow('Development')!).findByText('hunter3')).toBeInTheDocument();
    expect(api.find('GET', `${devSecrets}/DB_PASSWORD`)).toHaveLength(1);
    expect(api.find('GET', `${envSecrets('prod')}/DB_PASSWORD`)).toHaveLength(0);
    expect(within(envRow('Production')!).getByText('Value not revealed')).toBeInTheDocument();

    const cached = JSON.stringify(
      app.queryClient
        .getQueryCache()
        .getAll()
        .map((q) => q.state.data),
    );
    expect(cached).not.toContain('hunter');
    expect(storedText()).not.toContain('hunter');
    expect(JSON.stringify(app.location())).not.toContain('hunter');

    await user.click(
      screen.getByRole('button', { name: 'Hide the value of DB_PASSWORD in Development' }),
    );
    expect(screen.queryByText('hunter3')).not.toBeInTheDocument();

    // Closing the key forgets a revealed value: opening it again shows the mask.
    await user.click(
      screen.getByRole('button', { name: 'Reveal the value of DB_PASSWORD in Development' }),
    );
    await within(envRow('Development')!).findByText('hunter3');
    await expand(user, 'DB_PASSWORD');
    await expand(user, 'DB_PASSWORD');
    expect(screen.queryByText('hunter3')).not.toBeInTheDocument();
  });

  it('copies one environment’s value from its row', async () => {
    const api = seeded();
    await openPage(api);
    const user = userEvent.setup();
    await expand(user, 'DB_PASSWORD');
    await user.click(
      within(envRow('Production')!).getByRole('button', {
        name: 'Copy the value of DB_PASSWORD in Production',
      }),
    );
    await waitFor(async () => expect(await navigator.clipboard.readText()).toBe('prod-pw'));
  });

  it('offers neither reveal nor copy where the value is out of reach, and says so', async () => {
    const api = seeded();
    api.permissions = [
      ...adminPermissions,
      {
        subject: 'secrets',
        inverted: true,
        action: ['readValue'],
        conditions: { secretName: 'TOKEN' },
      },
    ];
    await openPage(api);
    const user = userEvent.setup();
    await expand(user, 'TOKEN');
    const row = envRow('Development')!;
    expect(within(row).getByText('Value hidden from you')).toBeInTheDocument();
    expect(within(row).queryByRole('button', { name: /^Reveal/ })).not.toBeInTheDocument();
    expect(within(row).queryByRole('button', { name: /^Copy/ })).not.toBeInTheDocument();
    await user.click(within(row).getByRole('button', { name: 'Actions for TOKEN in Development' }));
    expect(await screen.findByRole('menuitem', { name: 'Open' })).toBeInTheDocument();
  });

  it('shows the hidden badge when the server keeps a value back on reveal', async () => {
    const api = seeded();
    api.secrets.push({
      key: 'DB_ROOT_PASSWORD',
      comment: '',
      versions: ['a'],
      updatedAt: at,
      hidden: true,
    });
    await openPage(api);
    const user = userEvent.setup();
    await expand(user, 'DB_ROOT_PASSWORD');
    await user.click(
      screen.getByRole('button', { name: 'Reveal the value of DB_ROOT_PASSWORD in Development' }),
    );
    expect(
      await within(envRow('Development')!).findByText('Value hidden from you'),
    ).toBeInTheDocument();
    expect(
      screen.queryByRole('button', { name: /^Reveal the value of DB_ROOT_PASSWORD/ }),
    ).not.toBeInTheDocument();
  });

  it('says No access in the row of an environment the caller cannot see into', async () => {
    const api = seeded();
    api.permissions = [
      ...adminPermissions,
      {
        subject: 'secrets',
        action: ['describeSecret'],
        inverted: true,
        conditions: { environment: 'prod' },
      },
    ];
    await openPage(api);
    const user = userEvent.setup();
    await expand(user, 'DB_PASSWORD');
    const row = envRow('Production')!;
    expect(within(row).getByText('No access')).toBeInTheDocument();
    expect(within(row).queryByRole('button')).toBeNull();
  });

  it('edits and adds a key in one environment from its row menu', async () => {
    const api = seeded();
    const app = await openPage(api);
    const user = userEvent.setup();
    await expand(user, 'DB_PASSWORD');
    await user.click(screen.getByRole('button', { name: 'Actions for DB_PASSWORD in Production' }));
    await user.click(await screen.findByRole('menuitem', { name: 'Edit' }));
    await screen.findByRole('dialog');
    await waitFor(() =>
      expect(app.location().search).toEqual({
        project: 'homelab',
        key: 'DB_PASSWORD',
        keyEnv: 'prod',
      }),
    );
    await user.keyboard('{Escape}');
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());

    await user.click(screen.getByRole('button', { name: 'Actions for DB_PASSWORD in Staging' }));
    await user.click(await screen.findByRole('menuitem', { name: 'Add' }));
    const sheet = await screen.findByRole('dialog');
    expect(within(sheet).getByLabelText(/^Key/)).toHaveValue('DB_PASSWORD');
    expect(app.location().search).toEqual({
      project: 'homelab',
      key: 'DB_PASSWORD',
      keyEnv: 'staging',
    });
  });

  it('moves and deletes one environment’s copy from its row menu', async () => {
    const api = seeded();
    await openPage(api);
    const user = userEvent.setup();
    await expand(user, 'DB_PASSWORD');

    await user.click(
      screen.getByRole('button', { name: 'Actions for DB_PASSWORD in Development' }),
    );
    await user.click(await screen.findByRole('menuitem', { name: 'Move' }));
    const dialog = await screen.findByRole('dialog', { name: /Move DB_PASSWORD/ });
    expect(dialog).toHaveTextContent('Only its copy in Development moves.');
    const destination = within(dialog).getByLabelText(/^Destination folder/);
    await user.clear(destination);
    await user.type(destination, '/jellyfin');
    await user.click(within(dialog).getByRole('button', { name: 'Move' }));
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    expect(api.find('POST', `${devSecrets}:move`)[0].body).toEqual({
      from: '/',
      to: '/jellyfin',
      keys: ['DB_PASSWORD'],
    });
    await waitFor(() =>
      expect(within(envRow('Development')!).getByText('Missing')).toBeInTheDocument(),
    );

    await user.click(screen.getByRole('button', { name: 'Actions for DB_PASSWORD in Production' }));
    await user.click(await screen.findByRole('menuitem', { name: 'Delete' }));
    const confirm = await screen.findByRole('alertdialog');
    expect(confirm).toHaveTextContent('Delete DB_PASSWORD?');
    await user.click(within(confirm).getByRole('button', { name: 'Delete' }));
    await waitFor(() => expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument());
    expect(api.find('DELETE', `${envSecrets('prod')}/DB_PASSWORD`)).toHaveLength(1);
  });

  it('leaves Move and Delete out of a row menu the caller may not remove from', async () => {
    const api = seeded();
    api.permissions = [
      { subject: 'secrets', action: ['describeSecret', 'readValue', 'create'] },
      { subject: 'secret-folders', action: ['read'] },
    ];
    await openPage(api);
    const user = userEvent.setup();
    await expand(user, 'API_KEY');
    await user.click(screen.getByRole('button', { name: 'Actions for API_KEY in Development' }));
    expect(await screen.findByRole('menuitem', { name: 'Open' })).toBeInTheDocument();
    expect(screen.queryByRole('menuitem', { name: 'Move' })).not.toBeInTheDocument();
    expect(screen.queryByRole('menuitem', { name: 'Delete' })).not.toBeInTheDocument();
  });

  it('adds a missing key to that environment, prefilled', async () => {
    const api = seeded();
    const app = await openPage(api);
    const user = userEvent.setup();
    await user.click(screen.getByRole('button', { name: 'Add DB_PASSWORD to Staging' }));
    const sheet = await screen.findByRole('dialog');
    expect(within(sheet).getByLabelText(/^Key/)).toHaveValue('DB_PASSWORD');
    expect(chips(sheet)).toEqual(['Staging']);
    await waitFor(() =>
      expect(app.location().search).toEqual({
        project: 'homelab',
        key: 'DB_PASSWORD',
        keyEnv: 'staging',
      }),
    );
    await user.click(within(sheet).getByLabelText(/^Value/));
    await user.keyboard('staging-pw');
    await user.click(within(sheet).getByRole('button', { name: 'Create' }));

    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    const [put] = api.find('PUT', `${envSecrets('staging')}/DB_PASSWORD`);
    expect(put.body).toEqual({ value: 'staging-pw', comment: '', add: true });
    expect(
      await screen.findByRole('button', { name: 'Open DB_PASSWORD in Staging' }),
    ).toBeInTheDocument();
    expect(app.location().search).toEqual({ project: 'homelab' });
  });

  it('shows a missing key as a word where the caller may not create it', async () => {
    const api = seeded();
    // May add keys in development only.
    api.permissions = [
      { subject: 'secrets', action: ['describeSecret', 'readValue'] },
      { subject: 'secrets', action: ['create'], conditions: { environment: 'dev' } },
      { subject: 'secret-folders', action: ['read'] },
    ];
    await openPage(api);
    const missing = cell('DB_PASSWORD', 'Staging');
    expect(missing).toHaveTextContent('Missing');
    expect(within(missing).queryByRole('button')).toBeNull();
    expect(
      within(cell('PROD_ONLY', 'Development')).getByRole('button', {
        name: 'Add PROD_ONLY to Development',
      }),
    ).toBeInTheDocument();
  });

  it('creates a secret in the environment picked in the panel', async () => {
    const api = seeded();
    await openPage(api, `${secretsPath()}&env=${encodeURIComponent('["staging","prod"]')}`);
    const user = userEvent.setup();
    await user.click(screen.getByRole('button', { name: 'Add secret' }));
    const sheet = await screen.findByRole('dialog');
    // With no project defaults it starts in every environment, whatever the
    // table shows.
    expect(chips(sheet)).toEqual(['Development', 'Staging', 'Production']);
    await user.click(within(sheet).getByRole('button', { name: 'Remove Development' }));
    await user.click(within(sheet).getByRole('button', { name: 'Remove Staging' }));
    await waitFor(() => expect(chips(sheet)).toEqual(['Production']));

    await user.type(within(sheet).getByLabelText(/^Key/), 'TZ');
    await user.click(within(sheet).getByLabelText(/^Value/));
    await user.keyboard('UTC');
    await user.type(within(sheet).getByLabelText(/^Comment/), 'timezone');
    await user.click(within(sheet).getByRole('button', { name: 'Create' }));

    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    expect(api.find('PUT', `${devSecrets}/TZ`)).toHaveLength(0);
    expect(api.find('PUT', `${envSecrets('staging')}/TZ`)).toHaveLength(0);
    const [put] = api.find('PUT', `${envSecrets('prod')}/TZ`);
    expect(put.body).toEqual({ value: 'UTC', comment: 'timezone', add: true });
    expect(
      await screen.findByRole('button', { name: 'Open TZ in Production' }),
    ).toBeInTheDocument();
  });

  it('creates a secret in every environment chosen, in the project order', async () => {
    const api = seeded();
    await openPage(api);
    const user = userEvent.setup();
    await user.click(screen.getByRole('button', { name: 'Add secret' }));
    const sheet = await screen.findByRole('dialog');
    expect(chips(sheet)).toEqual(['Development', 'Staging', 'Production']);
    // One taken out and picked again goes back to its place in the project.
    await user.click(within(sheet).getByRole('button', { name: 'Remove Development' }));
    await user.click(within(sheet).getByRole('combobox', { name: 'Environments' }));
    await user.click(await screen.findByRole('option', { name: 'Development' }));
    await waitFor(() => expect(chips(sheet)).toEqual(['Development', 'Staging', 'Production']));

    await user.type(within(sheet).getByLabelText(/^Key/), 'TZ');
    await user.click(within(sheet).getByLabelText(/^Value/));
    await user.keyboard('UTC');
    await user.click(within(sheet).getByRole('button', { name: 'Create' }));

    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    for (const env of ['dev', 'staging', 'prod']) {
      const [put] = api.find('PUT', `${envSecrets(env)}/TZ`);
      expect(put.body).toEqual({ value: 'UTC', comment: '', add: true });
    }
    expect(await screen.findByRole('button', { name: 'Open TZ in Staging' })).toBeInTheDocument();
  });

  it("starts a new secret in the project's default environments the caller may create in", async () => {
    const api = seeded();
    api.projects[0].defaultEnvironments = ['staging', 'prod'];
    api.permissions = [
      { subject: 'secrets', action: ['describeSecret', 'readValue'] },
      {
        subject: 'secrets',
        action: ['create'],
        conditions: { environment: { $in: ['dev', 'prod'] } },
      },
      { subject: 'secret-folders', action: ['read'] },
    ];
    await openPage(api);
    const user = userEvent.setup();
    await user.click(screen.getByRole('button', { name: 'Add secret' }));
    const sheet = await screen.findByRole('dialog');
    expect(chips(sheet)).toEqual(['Production']);
  });

  it("starts in the missing cell's environment whatever the project's defaults say", async () => {
    const api = seeded();
    api.projects[0].defaultEnvironments = ['dev', 'prod'];
    await openPage(api);
    const user = userEvent.setup();
    await user.click(screen.getByRole('button', { name: 'Add DB_PASSWORD to Staging' }));
    expect(chips(await screen.findByRole('dialog'))).toEqual(['Staging']);
  });

  it('asks before an add overwrites a key another environment already holds', async () => {
    const api = seeded();
    api.projects[0].defaultEnvironments = ['staging', 'prod'];
    await openPage(api);
    const user = userEvent.setup();
    await user.click(screen.getByRole('button', { name: 'Add DB_PASSWORD to Staging' }));
    const sheet = await screen.findByRole('dialog');
    await user.click(within(sheet).getByRole('combobox', { name: 'Environments' }));
    await user.click(await screen.findByRole('option', { name: 'Production' }));
    await user.click(within(sheet).getByLabelText(/^Value/));
    await user.keyboard('pw');
    await user.click(within(sheet).getByRole('button', { name: 'Create' }));

    // Staging was written; Production holds the key, so it waits for a yes.
    expect(await within(sheet).findByText(/already a secret with that key/)).toBeInTheDocument();
    expect(within(sheet).getByRole('alert')).toHaveTextContent('In Production');
    expect(chips(sheet)).toEqual(['Production']);
    expect(api.find('PUT', `${envSecrets('staging')}/DB_PASSWORD`)).toHaveLength(1);

    await user.click(within(sheet).getByRole('button', { name: 'Save anyway' }));
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    const puts = api.find('PUT', `${envSecrets('prod')}/DB_PASSWORD`);
    expect(puts.map((p) => p.body)).toEqual([
      { value: 'pw', comment: '', add: true },
      { value: 'pw', comment: '', add: true, acknowledgeWarnings: true },
    ]);
  });

  it('refuses an add over a key that is there when the project says to', async () => {
    const api = seeded();
    api.projects[0].secretOverwrite = 'error';
    await openPage(api);
    const user = userEvent.setup();
    await user.click(screen.getByRole('button', { name: 'Add secret' }));
    const sheet = await screen.findByRole('dialog');
    await user.type(within(sheet).getByLabelText(/^Key/), 'API_KEY');
    await user.click(within(sheet).getByLabelText(/^Value/));
    await user.keyboard('k2');
    await user.click(within(sheet).getByRole('button', { name: 'Create' }));

    expect(await within(sheet).findByText(/Not saved in/)).toHaveTextContent(
      'Not saved in Development: There is already a secret with that key in /.',
    );
    expect(within(sheet).queryByRole('button', { name: 'Save anyway' })).not.toBeInTheDocument();
    expect(api.secrets.find((s) => s.key === 'API_KEY')?.versions).toEqual(['k']);
  });

  it('keeps only the environments not yet written when one fails', async () => {
    const api = seeded();
    await openPage(api);
    const user = userEvent.setup();
    await user.click(screen.getByRole('button', { name: 'Add secret' }));
    const sheet = await screen.findByRole('dialog');
    expect(chips(sheet)).toEqual(['Development', 'Staging', 'Production']);
    await user.type(within(sheet).getByLabelText(/^Key/), 'TZ');
    await user.click(within(sheet).getByLabelText(/^Value/));
    await user.keyboard('UTC');
    const undo = api.fails('PUT', `${envSecrets('staging')}/TZ`, 500, 'internal');
    await user.click(within(sheet).getByRole('button', { name: 'Create' }));

    // Development was written; Staging failed, so it and Production are left.
    expect(await within(sheet).findByText(/Not saved in/)).toHaveTextContent(/Staging/);
    expect(chips(sheet)).toEqual(['Staging', 'Production']);
    expect(api.find('PUT', `${devSecrets}/TZ`)).toHaveLength(1);
    expect(api.find('PUT', `${envSecrets('prod')}/TZ`)).toHaveLength(0);

    undo();
    await user.click(within(sheet).getByRole('button', { name: 'Create' }));
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    expect(api.find('PUT', `${devSecrets}/TZ`)).toHaveLength(1);
    expect(api.find('PUT', `${envSecrets('staging')}/TZ`)).toHaveLength(2);
    expect(api.find('PUT', `${envSecrets('prod')}/TZ`)).toHaveLength(1);
  });

  it('offers only the environments the caller may create in, and no button without one', async () => {
    const api = seeded();
    api.permissions = [
      { subject: 'secrets', action: ['describeSecret', 'readValue'] },
      { subject: 'secrets', action: ['create'], conditions: { environment: 'staging' } },
      { subject: 'secret-folders', action: ['read'] },
    ];
    await openPage(api);
    const user = userEvent.setup();
    await user.click(screen.getByRole('button', { name: 'Add secret' }));
    const sheet = await screen.findByRole('dialog');
    expect(chips(sheet)).toEqual(['Staging']);
    await user.click(within(sheet).getByRole('combobox', { name: 'Environments' }));
    expect(await screen.findAllByRole('option')).toHaveLength(1);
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
    expect(api.find('PUT', `${devSecrets}/DB%3AHOST`)[0].body).toEqual({
      value: 'h',
      comment: '',
      add: true,
    });

    await user.click(within(sheet).getByRole('button', { name: 'Save anyway' }));
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    const puts = api.find('PUT', `${devSecrets}/DB%3AHOST`);
    expect(puts).toHaveLength(2);
    expect(puts[1].body).toEqual({
      value: 'h',
      comment: '',
      add: true,
      acknowledgeWarnings: true,
    });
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

  it('deletes one environment’s copy through the confirm dialog', async () => {
    const api = seeded();
    await openPage(api);
    const user = userEvent.setup();
    await user.click(screen.getByRole('button', { name: 'Open DB_PASSWORD in Production' }));
    const sheet = await screen.findByRole('dialog');
    await user.click(await within(sheet).findByRole('button', { name: 'Delete' }));
    const confirm = await screen.findByRole('alertdialog');
    expect(confirm).toHaveTextContent('Delete DB_PASSWORD?');
    await user.click(within(confirm).getByRole('button', { name: 'Delete' }));
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    expect(api.find('DELETE', `${envSecrets('prod')}/DB_PASSWORD`)).toHaveLength(1);
    // Development still holds it.
    expect(
      await screen.findByRole('button', { name: 'Add DB_PASSWORD to Production' }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole('button', { name: 'Open DB_PASSWORD in Development' }),
    ).toBeInTheDocument();
  });

  it('moves one environment’s copy of a key from its panel', async () => {
    const api = seeded();
    await openPage(api);
    const user = userEvent.setup();
    await user.click(screen.getByRole('button', { name: 'Open DB_PASSWORD in Development' }));
    const sheet = await screen.findByRole('dialog');
    await user.click(await within(sheet).findByRole('button', { name: 'Move' }));
    const dialog = await screen.findByRole('dialog', { name: /Move DB_PASSWORD/ });
    expect(dialog).toHaveTextContent('Only its copy in Development moves.');
    const destination = within(dialog).getByLabelText(/^Destination folder/);
    await user.clear(destination);
    await user.type(destination, '/jellyfin');
    await user.click(within(dialog).getByRole('button', { name: 'Move' }));

    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    expect(api.find('POST', `${devSecrets}:move`)[0].body).toEqual({
      from: '/',
      to: '/jellyfin',
      keys: ['DB_PASSWORD'],
    });
    // Production's copy stays where it was.
    expect(
      await screen.findByRole('button', { name: 'Add DB_PASSWORD to Development' }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole('button', { name: 'Open DB_PASSWORD in Production' }),
    ).toBeInTheDocument();
  });

  it('leaves Move and Delete off a key the caller may not remove', async () => {
    const api = seeded();
    // May read, and may add a key, but never take one away.
    api.permissions = [
      { subject: 'secrets', action: ['describeSecret', 'readValue', 'create'] },
      { subject: 'secret-folders', action: ['read'] },
    ];
    await openPage(api);
    const user = userEvent.setup();
    await user.click(screen.getByRole('button', { name: 'Open API_KEY in Development' }));
    const sheet = await screen.findByRole('dialog');
    expect(await within(sheet).findByRole('button', { name: 'Reveal' })).toBeInTheDocument();
    expect(within(sheet).queryByRole('button', { name: 'Delete' })).not.toBeInTheDocument();
    expect(within(sheet).queryByRole('button', { name: 'Move' })).not.toBeInTheDocument();
  });

  it('invalidates the folders, the listings and the overview on save and on delete', async () => {
    const api = seeded();
    const app = await openPage(api);
    const user = userEvent.setup();

    // As if another folder's overview had already been fetched: a write here
    // should leave that cache stale. Priming and reading it back need the
    // query's own exact key; invalidating matches on the shared prefix.
    const other = overviewQueryOptions('homelab', {
      path: '/jellyfin',
      search: '',
      env: [],
      limit: 50,
      cursor: null,
    });
    await app.queryClient.ensureQueryData(other);
    expect(app.queryClient.getQueryState(other.queryKey)?.isInvalidated).toBe(false);

    await user.click(screen.getByRole('button', { name: 'Open API_KEY in Development' }));
    const editSheet = await screen.findByRole('dialog');
    await user.type(await within(editSheet).findByLabelText(/^Comment/), 'looked up');
    await user.click(within(editSheet).getByRole('button', { name: 'Save' }));
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    expect(app.queryClient.getQueryState(other.queryKey)?.isInvalidated).toBe(true);

    await app.queryClient.refetchQueries({ queryKey: overviewKey('homelab') });
    expect(app.queryClient.getQueryState(other.queryKey)?.isInvalidated).toBe(false);

    await user.click(screen.getByRole('button', { name: 'Open TOKEN in Development' }));
    const deleteSheet = await screen.findByRole('dialog');
    await user.click(await within(deleteSheet).findByRole('button', { name: 'Delete' }));
    const confirm = await screen.findByRole('alertdialog');
    await user.click(within(confirm).getByRole('button', { name: 'Delete' }));
    await waitFor(() => expect(screen.queryByText('TOKEN')).not.toBeInTheDocument());
    expect(app.queryClient.getQueryState(other.queryKey)?.isInvalidated).toBe(true);
  });

  it('creates a folder in the project’s tree, at the folder being looked at', async () => {
    const api = seeded();
    await openPage(api, secretsPath('homelab', 'jellyfin'));
    const user = userEvent.setup();
    await user.click(screen.getByRole('button', { name: 'New folder' }));
    const dialog = await screen.findByRole('dialog');
    expect(dialog).toHaveTextContent('for every environment');
    await user.type(within(dialog).getByLabelText(/^Name/), 'plugins');
    await user.click(within(dialog).getByRole('button', { name: 'Create folder' }));

    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    const [post] = api.find('POST', foldersPath);
    expect(post.body).toEqual({ path: '/jellyfin', name: 'plugins', description: '' });
    expect(await screen.findByText('plugins')).toBeInTheDocument();
    expect(cell('plugins', 'Production')).toHaveTextContent('0 keys');
  });

  it('renames a folder from its row menu, taking every environment’s keys along', async () => {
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
    const [patch] = api.find('PATCH', `${foldersPath}/f-homelab-%2Fjellyfin`);
    expect(patch.body).toEqual({ name: 'media', description: '' });
    expect(await screen.findByText('media')).toBeInTheDocument();
    expect(
      api.secrets.filter((s) => s.key === 'MEDIA_KEY').map((s) => `${s.env ?? 'dev'}:${s.path}`),
    ).toEqual(['dev:/media', 'staging:/media']);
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
    expect(api.find('PATCH', `${foldersPath}/f-homelab-%2Fjellyfin`)[0].body).toEqual({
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
    expect(api.find('PATCH', `${foldersPath}/f-homelab-%2Fjellyfin`)).toHaveLength(0);
  });

  it('says a folder’s keys go in every environment before deleting it', async () => {
    const api = seeded();
    await openPage(api);
    const user = userEvent.setup();
    await user.click(screen.getByRole('button', { name: 'Actions for the folder jellyfin' }));
    await user.click(await screen.findByRole('menuitem', { name: 'Delete' }));
    const confirm = await screen.findByRole('alertdialog');
    expect(confirm).toHaveTextContent('in every environment');
    expect(within(confirm).getByText(/1 folder · 2 keys/)).toBeInTheDocument();
    await user.click(within(confirm).getByRole('button', { name: 'Delete' }));

    await waitFor(() => expect(screen.queryByText('jellyfin')).not.toBeInTheDocument());
    const [del] = api.find('DELETE', `${foldersPath}/f-homelab-%2Fjellyfin`);
    expect(del.query.get('recursive')).toBe('true');
    expect(api.folders).toEqual([]);
    expect(api.secrets.some((s) => s.key === 'MEDIA_KEY' || s.key === 'REPLICA_URL')).toBe(false);
  });

  it('deletes an empty folder on its own', async () => {
    const api = seeded();
    api.folders.push({ path: '/empty' });
    await openPage(api);
    const user = userEvent.setup();
    await user.click(screen.getByRole('button', { name: 'Actions for the folder empty' }));
    await user.click(await screen.findByRole('menuitem', { name: 'Delete' }));
    const confirm = await screen.findByRole('alertdialog');
    expect(confirm).toHaveTextContent('The folder is removed from every environment.');
    await user.click(within(confirm).getByRole('button', { name: 'Delete' }));
    await waitFor(() => expect(screen.queryByText('empty')).not.toBeInTheDocument());
    expect(api.find('DELETE', `${foldersPath}/f-homelab-%2Fempty`)[0].query.get('recursive')).toBe(
      null,
    );
  });

  it('refuses a plain delete while another environment still holds a key there', async () => {
    const api = seeded();
    // Production holds a key the caller cannot see: the folder looks empty.
    api.folders.push({ path: '/sealed' });
    api.secrets.push({
      key: 'SEALED',
      comment: '',
      versions: ['s'],
      updatedAt: at,
      env: 'prod',
      path: '/sealed',
    });
    api.permissions = [
      ...adminPermissions,
      {
        subject: 'secrets',
        action: ['describeSecret'],
        inverted: true,
        conditions: { environment: 'prod', secretPath: '/sealed' },
      },
    ];
    await openPage(api);
    const user = userEvent.setup();
    await user.click(screen.getByRole('button', { name: 'Actions for the folder sealed' }));
    await user.click(await screen.findByRole('menuitem', { name: 'Delete' }));
    const confirm = await screen.findByRole('alertdialog');
    await user.click(within(confirm).getByRole('button', { name: 'Delete' }));
    expect(await within(confirm).findByText(/not empty/i)).toBeInTheDocument();
    expect(api.secrets.some((s) => s.key === 'SEALED')).toBe(true);
  });

  it('leaves out the controls the caller has no rule for', async () => {
    const api = seeded();
    // A viewer: they may see the keys and read them, and may neither add nor
    // remove one, nor touch a folder.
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
    expect(screen.queryByRole('button', { name: /^Add / })).not.toBeInTheDocument();
    const user = userEvent.setup();
    await user.click(screen.getByRole('button', { name: 'Open API_KEY in Development' }));
    const sheet = await screen.findByRole('dialog');
    expect(await within(sheet).findByRole('button', { name: 'Reveal' })).toBeInTheDocument();
    expect(within(sheet).queryByRole('button', { name: 'Delete' })).not.toBeInTheDocument();
  });

  it('offers New folder only where the caller may create one, by path alone', async () => {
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
    await openPage(api, secretsPath('homelab', 'jellyfin'));
    expect(await screen.findByRole('button', { name: 'New folder' })).toBeInTheDocument();
  });

  it('reads a folder out of the address', async () => {
    const api = seeded();
    await openPage(api, secretsPath('homelab', 'jellyfin/db'));
    await screen.findByText('REPLICA_URL');
    expect(screen.queryByText('DB_PASSWORD')).not.toBeInTheDocument();
    expect(api.find('GET', overviewUrl).at(-1)?.query.get('path')).toBe('/jellyfin/db');
  });

  it('opens a key straight away when the address names it and its environment', async () => {
    const api = seeded();
    renderApp(api, `${secretsPath()}&key=DB_PASSWORD&keyEnv=prod`);
    const sheet = await screen.findByRole('dialog');
    expect(within(sheet).getByRole('heading', { name: 'DB_PASSWORD' })).toBeInTheDocument();
    expect(within(sheet).getByText('Production')).toBeInTheDocument();
    expect(api.find('GET', `${envSecrets('prod')}/DB_PASSWORD`)).toHaveLength(0);
  });

  it('prefills the new-secret panel when the address names a key that environment lacks', async () => {
    const api = seeded();
    renderApp(api, `${secretsPath()}&key=NEW_KEY&keyEnv=staging`);
    const sheet = await screen.findByRole('dialog');
    expect(within(sheet).getByLabelText(/^Key/)).toHaveValue('NEW_KEY');
    expect(chips(sheet)).toEqual(['Staging']);
  });

  it('opens nothing for an environment the project does not have', async () => {
    const api = seeded();
    await openPage(api, `${secretsPath()}&key=DB_PASSWORD&keyEnv=qa`);
    await screen.findByText('DB_PASSWORD');
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
  });

  // The address follows the panel, so a reload or a Back never reopens a key
  // that was closed, or the one that was open before this one.
  it('writes the open key into the address and takes it out again', async () => {
    const api = seeded();
    const app = await openPage(api, `${secretsPath()}&env=${encodeURIComponent('["dev"]')}`);
    const user = userEvent.setup();

    await user.click(screen.getByRole('button', { name: 'Open DB_PASSWORD in Development' }));
    await screen.findByRole('dialog');
    await waitFor(() =>
      expect(app.location().search).toEqual({
        project: 'homelab',
        env: ['dev'],
        key: 'DB_PASSWORD',
        keyEnv: 'dev',
      }),
    );

    await user.keyboard('{Escape}');
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    await waitFor(() =>
      expect(app.location().search).toEqual({ project: 'homelab', env: ['dev'] }),
    );

    await user.click(screen.getByRole('button', { name: 'Open API_KEY in Development' }));
    await screen.findByRole('dialog');
    await waitFor(() =>
      expect(app.location().search).toEqual({
        project: 'homelab',
        env: ['dev'],
        key: 'API_KEY',
        keyEnv: 'dev',
      }),
    );
  });

  it('takes the key out of the address when the new-secret panel is opened instead', async () => {
    const api = seeded();
    const app = renderApp(api, `${secretsPath()}&key=DB_PASSWORD&keyEnv=dev`);
    await screen.findByRole('dialog');
    const user = userEvent.setup();
    await user.keyboard('{Escape}');
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());

    await user.click(screen.getByRole('button', { name: 'Add secret' }));
    const sheet = await screen.findByRole('dialog');
    expect(within(sheet).getByLabelText(/^Key/)).toHaveValue('');
    expect(app.location().search).toEqual({ project: 'homelab' });
  });

  // This route reads and rewrites the URL, so it needs a browser history as
  // well as the memory one: only there does the router re-match what the
  // rewrite did, exactly as a browser does.
  it('rewrites the real address through the router, not around it', async () => {
    const api = seeded();
    const app = renderAppInBrowser(api, `${secretsPath()}&key=API_KEY&keyEnv=dev`);
    await screen.findByRole('dialog');
    expect(new URLSearchParams(window.location.search).get('key')).toBe('API_KEY');

    const user = userEvent.setup();
    await user.keyboard('{Escape}');
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    // The address is clean and the router still matches this page: a raw
    // history rewrite would have sent it off to sign in instead.
    await waitFor(() => expect(window.location.search).toBe('?project=homelab'));
    expect(window.location.pathname + window.location.search).toBe(secretsPath());
    expect(app.location().href).toBe(secretsPath());
    expect(screen.getByText('API_KEY')).toBeInTheDocument();

    // The filter lands in the real address and survives the round trip.
    await chooseEnvironments(user, 'Development', 'Staging');
    await waitFor(() =>
      expect(new URLSearchParams(window.location.search).get('env')).toBe('["prod"]'),
    );
    expect(app.location().search).toEqual({ project: 'homelab', env: ['prod'] });
    expect(columns().slice(1, -1)).toEqual(['Production']);

    // And opening a key puts it back beside the filter, with the panel on it.
    await user.click(screen.getByRole('button', { name: 'Open DB_PASSWORD in Production' }));
    await screen.findByRole('dialog');
    await waitFor(() =>
      expect(new URLSearchParams(window.location.search).get('keyEnv')).toBe('prod'),
    );
    expect(new URLSearchParams(window.location.search).get('key')).toBe('DB_PASSWORD');
    expect(window.location.href).not.toContain('prod-pw');
  });

  it('reopens the panel and the filter from a real address on load', async () => {
    const api = seeded();
    const app = renderAppInBrowser(
      api,
      `${secretsPath()}&env=${encodeURIComponent('["prod"]')}&key=DB_PASSWORD&keyEnv=prod`,
    );
    const sheet = await screen.findByRole('dialog');
    expect(within(sheet).getByRole('heading', { name: 'DB_PASSWORD' })).toBeInTheDocument();
    expect(app.location().search).toEqual({
      project: 'homelab',
      env: ['prod'],
      key: 'DB_PASSWORD',
      keyEnv: 'prod',
    });
    expect(columns().slice(1, -1)).toEqual(['Production']);
  });

  it('reopens a key from a real address when it sits on another page, and closes it for good', async () => {
    const api = fakeApi({ signedIn: true });
    for (let i = 10; i < 30; i++) {
      api.secrets.push({ key: `KEY_${i}`, comment: '', versions: ['v'], updatedAt: at });
    }
    localStorage.setItem('hearthkey.pageSize', '10');
    const app = renderAppInBrowser(api, `${secretsPath()}&key=KEY_27&keyEnv=dev`);
    const sheet = await screen.findByRole('dialog');
    expect(within(sheet).getByRole('heading', { name: 'KEY_27' })).toBeInTheDocument();

    const user = userEvent.setup();
    await user.keyboard('{Escape}');
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    expect(app.location().search).toEqual({ project: 'homelab' });
    expect(window.location.search).toBe('?project=homelab');
    await settle(150);
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
  });

  it('pages in a handful of commits and then stays quiet', async () => {
    const api = fakeApi({ signedIn: true });
    for (let i = 10; i < 40; i++) {
      api.secrets.push({ key: `KEY_${i}`, comment: '', versions: ['v'], updatedAt: at });
    }
    localStorage.setItem('hearthkey.pageSize', '10');
    const app = await openPage(api);
    await settle();
    const before = app.commits();
    const user = userEvent.setup();
    const pages = screen.getByRole('navigation', { name: 'Pages' });
    await user.click(within(pages).getByRole('button', { name: 'Next page' }));
    await waitFor(() => expect(pages).toHaveTextContent('11–20 of 30'));
    await settle();
    const paged = app.commits();
    expect(paged - before).toBeLessThan(30);
    await settle(150);
    expect(app.commits()).toBe(paged);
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
    await user.click(screen.getByRole('button', { name: 'Open DB_PASSWORD in Development' }));
    await screen.findByRole('dialog');
    await settle();
    const opened = app.commits();
    expect(opened - before).toBeLessThan(30);

    // Nothing is waiting to run: an open panel costs no further commits.
    await settle(150);
    expect(app.commits()).toBe(opened);
  });

  it('pages folders then keys on the server, and starts again at the first page when filtered', async () => {
    const api = fakeApi({ signedIn: true });
    api.folders.push({ path: '/alpha', updatedAt: at }, { path: '/beta', updatedAt: at });
    for (let i = 10; i < 40; i++) {
      api.secrets.push({ key: `KEY_${i}`, comment: '', versions: ['v'], updatedAt: at });
    }
    renderApp(api, secretsPath());
    const user = userEvent.setup();

    // Fifty rows a page by default: everything fits, and the control is there anyway.
    const pages = await screen.findByRole('navigation', { name: 'Pages' });
    expect(pages).toHaveTextContent('1–32 of 32');
    expect(within(pages).getByRole('button', { name: 'Next page' })).toBeDisabled();
    expect(folderPath()).toHaveTextContent('2 folders · 30 keys');

    await choosePageSize(user, 10, pages);
    await waitFor(() => expect(pages).toHaveTextContent('1–10 of 32'));
    expect(localStorage.getItem('hearthkey.pageSize')).toBe('10');
    expect(api.find('GET', overviewUrl).at(-1)!.query.toString()).toBe('path=%2F&limit=10');
    // Both folders come first; the page ends with the eighth key.
    expect(screen.getByRole('link', { name: 'alpha' })).toBeInTheDocument();
    expect(screen.getByText('KEY_17')).toBeInTheDocument();
    expect(screen.queryByText('KEY_18')).not.toBeInTheDocument();
    expect(within(pages).getByRole('button', { name: 'Previous page' })).toBeDisabled();

    await user.click(within(pages).getByRole('button', { name: 'Next page' }));
    await waitFor(() => expect(pages).toHaveTextContent('11–20 of 32'));
    expect(screen.getByText('KEY_18')).toBeInTheDocument();
    expect(screen.queryByRole('link', { name: 'alpha' })).not.toBeInTheDocument();
    expect(api.find('GET', overviewUrl).at(-1)!.query.get('cursor')).toBeTruthy();
    // The summary counts the whole folder, not the page.
    expect(folderPath()).toHaveTextContent('2 folders · 30 keys');

    // Opening a key on the second page keeps the table where it was.
    await user.click(screen.getByRole('button', { name: 'Open KEY_18 in Development' }));
    await screen.findByRole('dialog');
    expect(pages).toHaveTextContent('11–20 of 32');

    await user.keyboard('{Escape}');
    await user.type(screen.getByRole('searchbox', { name: 'Filter this folder' }), 'KEY_1');
    await waitFor(() => expect(pages).toHaveTextContent('1–10 of 10'));
    expect(screen.getByText('KEY_10')).toBeInTheDocument();
    const filtered = api.find('GET', overviewUrl).at(-1)!;
    expect(filtered.query.get('search')).toBe('KEY_1');
    expect(filtered.query.has('cursor')).toBe(false);
  });

  it('starts again at the first page when the page size changes', async () => {
    const api = fakeApi({ signedIn: true });
    for (let i = 10; i < 70; i++) {
      api.secrets.push({ key: `KEY_${i}`, comment: '', versions: ['v'], updatedAt: at });
    }
    localStorage.setItem('hearthkey.pageSize', '10');
    renderApp(api, secretsPath());
    const user = userEvent.setup();

    const pages = await screen.findByRole('navigation', { name: 'Pages' });
    for (let n = 2; n <= 4; n++) {
      await user.click(within(pages).getByRole('button', { name: 'Next page' }));
      await waitFor(() => expect(pages).toHaveTextContent(`${n * 10 - 9}–${n * 10} of 60`));
    }
    await choosePageSize(user, 25, pages);
    await waitFor(() => expect(pages).toHaveTextContent('1–25 of 60'));
    const last = api.find('GET', overviewUrl).at(-1)!;
    expect(last.query.get('limit')).toBe('25');
    expect(last.query.has('cursor')).toBe(false);
  });

  it('asks for the environments shown, and keeps a key row only where one holds it', async () => {
    const api = seeded();
    await openPage(api, `${secretsPath()}&env=${encodeURIComponent('["prod","dev"]')}`);
    // In the project's order, once each, whatever order the address had.
    expect(api.find('GET', overviewUrl).at(-1)!.query.getAll('env')).toEqual(['dev', 'prod']);
  });

  it('opens a key the address names when it is not on the page on screen', async () => {
    const api = fakeApi({ signedIn: true });
    for (let i = 10; i < 30; i++) {
      api.secrets.push({ key: `KEY_${i}`, comment: '', versions: ['v'], updatedAt: at });
    }
    localStorage.setItem('hearthkey.pageSize', '10');
    // Straight onto the panel for a key on the second page, as a reload would.
    renderApp(api, `${secretsPath()}&key=KEY_25&keyEnv=dev`);

    const sheet = await screen.findByRole('dialog');
    expect(within(sheet).getByText('KEY_25')).toBeInTheDocument();
    expect(screen.getByRole('navigation', { name: 'Pages' })).toHaveTextContent('1–10 of 20');
    // Found on its own, by searching for it, not by paging through the folder.
    const lookup = api.find('GET', overviewUrl).find((c) => c.query.get('search') === 'KEY_25');
    expect(lookup?.query.has('env')).toBe(false);
  });

  it('steps back a page when a delete empties the last one', async () => {
    const api = fakeApi({ signedIn: true });
    for (let i = 10; i < 21; i++) {
      api.secrets.push({ key: `KEY_${i}`, comment: '', versions: ['v'], updatedAt: at });
    }
    localStorage.setItem('hearthkey.pageSize', '10');
    renderApp(api, secretsPath());
    const user = userEvent.setup();

    const pages = await screen.findByRole('navigation', { name: 'Pages' });
    await user.click(within(pages).getByRole('button', { name: 'Next page' }));
    await waitFor(() => expect(pages).toHaveTextContent('11–11 of 11'));
    await user.click(screen.getByRole('button', { name: 'Open KEY_20 in Development' }));
    const sheet = await screen.findByRole('dialog');
    await user.click(await within(sheet).findByRole('button', { name: 'Delete' }));
    const confirm = await screen.findByRole('alertdialog');
    await user.click(within(confirm).getByRole('button', { name: 'Delete' }));

    await waitFor(() => expect(pages).toHaveTextContent('1–10 of 10'));
    expect(screen.getByText('KEY_10')).toBeInTheDocument();
  });
});

describe('secrets, in the address', () => {
  /**
   * A root folder of five folders and twenty keys, in dev only: twenty-five
   * rows, folders first. Every other key is an `ALPHA_` one.
   */
  function crowded() {
    const api = fakeApi({ signedIn: true });
    for (let i = 0; i < 5; i++) api.folders.push({ path: `/folder-${i}`, updatedAt: at });
    for (let i = 10; i < 30; i++) {
      const key = `${i % 2 ? 'BETA' : 'ALPHA'}_${i}`;
      api.secrets.push({ key, comment: '', versions: ['v'], updatedAt: at });
    }
    return api;
  }
  const box = () => screen.getByRole('searchbox', { name: 'Filter this folder' });

  it('names the page, so a reload lands on it and Previous and Back work', async () => {
    localStorage.setItem('hearthkey.pageSize', '10');
    await expectPagingByAddress(crowded(), secretsPath(), [
      '1–10 of 25',
      '11–20 of 25',
      '21–25 of 25',
    ]);
  });

  it('keeps the search text, replacing the entry and dropping the page', async () => {
    localStorage.setItem('hearthkey.pageSize', '10');
    await expectSearchReplaces(crowded(), secretsPath(), box, 'ALPHA', {
      first: '1–10 of 25',
      second: '11–20 of 25',
      found: '1–10 of 10',
    });
  });

  it('shows the first page for a cursor the server refuses', async () => {
    localStorage.setItem('hearthkey.pageSize', '10');
    await expectBadCursorDropped(crowded(), secretsPath(), '1–10 of 25');
  });

  it('opens and closes the panel in place, keeping the page and the search', async () => {
    localStorage.setItem('hearthkey.pageSize', '10');
    renderAppInBrowser(crowded(), `${secretsPath()}&search=A`);
    const user = userEvent.setup();
    const pages = await pagesControl();
    // Every key has an A in it (ALPHA or BETA), and no folder does.
    await waitFor(() => expect(pages).toHaveTextContent('1–10 of 20'));
    await user.click(within(pages).getByRole('button', { name: 'Next page' }));
    await waitFor(() => expect(pages).toHaveTextContent('11–20 of 20'));
    const cursor = addressParams().get('cursor');
    expect(cursor).toBeTruthy();
    const entries = window.history.length;

    await user.click(screen.getByRole('button', { name: 'Open BETA_29 in Development' }));
    await screen.findByRole('dialog');
    await waitFor(() => expect(addressParams().get('key')).toBe('BETA_29'));
    expect(addressParams().get('cursor')).toBe(cursor);
    expect(addressParams().get('search')).toBe('A');
    expect(window.history.length).toBe(entries);

    await user.keyboard('{Escape}');
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    await waitFor(() => expect(addressParams().has('key')).toBe(false));
    expect(addressParams().get('cursor')).toBe(cursor);
    expect(addressParams().get('search')).toBe('A');
    expect(window.history.length).toBe(entries);
    expect(pages).toHaveTextContent('11–20 of 20');
    expect(box()).toHaveValue('A');
  });

  it('starts again at the first page when the environments shown change', async () => {
    localStorage.setItem('hearthkey.pageSize', '10');
    const api = crowded();
    renderAppInBrowser(api, secretsPath());
    const user = userEvent.setup();
    const pages = await pagesControl();
    await user.click(within(pages).getByRole('button', { name: 'Next page' }));
    await waitFor(() => expect(pages).toHaveTextContent('11–20 of 25'));
    const entries = window.history.length;

    await chooseEnvironments(user, 'Staging', 'Production');
    await waitFor(() => expect(addressParams().get('env')).toBe('["dev"]'));
    await waitFor(() => expect(pages).toHaveTextContent('1–10 of 25'));
    expect(addressParams().has('cursor')).toBe(false);
    expect(window.history.length).toBe(entries);
    expect(api.find('GET', overviewUrl).at(-1)!.query.has('cursor')).toBe(false);
  });

  it('leaves the search and the page behind in another folder', async () => {
    const api = crowded();
    api.folders.push({ path: '/folder-0/inner', updatedAt: at });
    renderAppInBrowser(api, `${secretsPath()}&search=folder`);
    await waitFor(async () => expect(await pagesControl()).toHaveTextContent('1–5 of 5'));
    expect(box()).toHaveValue('folder');
    const user = userEvent.setup();
    await user.click(screen.getByRole('link', { name: 'folder-0' }));
    await screen.findByText('inner');
    expect(addressParams().has('search')).toBe(false);
    expect(box()).toHaveValue('');
  });
});
