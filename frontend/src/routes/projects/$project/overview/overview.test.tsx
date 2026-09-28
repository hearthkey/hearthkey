// @vitest-environment jsdom
import { describe, expect, it } from 'vitest';
import { screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { adminPermissions, fakeApi, overviewPath, renderApp, secretsPath } from '@/test/harness';

const overviewUrl = '/api/v1/projects/homelab/secrets:overview';

const at = '2026-09-12T09:00:00.000Z';

/** The mix M2.2 draws: one identical key, two that differ, one blocked in prod, one folder that differs. */
function seeded() {
  const api = fakeApi({ signedIn: true });
  api.folders.push({ path: '/webhooks' });
  api.secrets.push(
    { key: 'DATABASE_URL', comment: '', versions: ['x'], updatedAt: at, env: 'dev' },
    { key: 'DATABASE_URL', comment: '', versions: ['x'], updatedAt: at, env: 'staging' },
    { key: 'DATABASE_URL', comment: '', versions: ['x'], updatedAt: at, env: 'prod' },
    { key: 'FEATURE_FLAGS', comment: '', versions: ['x'], updatedAt: at, env: 'dev' },
    { key: 'FEATURE_FLAGS', comment: '', versions: ['x'], updatedAt: at, env: 'staging' },
    { key: 'STRIPE_KEY', comment: '', versions: ['x'], updatedAt: at, env: 'dev' },
    { key: 'STRIPE_KEY', comment: '', versions: ['x'], updatedAt: at, env: 'staging' },
    { key: 'STRIPE_KEY', comment: '', versions: ['x'], updatedAt: at, env: 'prod' },
    {
      key: 'CLIENT_ID',
      comment: '',
      versions: ['x'],
      updatedAt: at,
      env: 'dev',
      path: '/webhooks',
    },
    {
      key: 'CLIENT_ID',
      comment: '',
      versions: ['x'],
      updatedAt: at,
      env: 'staging',
      path: '/webhooks',
    },
    {
      key: 'CLIENT_ID',
      comment: '',
      versions: ['x'],
      updatedAt: at,
      env: 'prod',
      path: '/webhooks',
    },
    { key: 'API_KEY', comment: '', versions: ['x'], updatedAt: at, env: 'dev', path: '/webhooks' },
    {
      key: 'API_KEY',
      comment: '',
      versions: ['x'],
      updatedAt: at,
      env: 'staging',
      path: '/webhooks',
    },
  );
  // Every rule but one describes everything; STRIPE_KEY in production is
  // blocked specifically, so it differs from a plain "missing" (D07).
  api.permissions = [
    ...adminPermissions,
    {
      subject: 'secrets',
      action: ['describeSecret'],
      inverted: true,
      conditions: { environment: 'prod', secretName: 'STRIPE_KEY' },
    },
  ];
  return api;
}

describe('overview', () => {
  it('shows folder rows above key rows, and only what differs by default', async () => {
    const api = seeded();
    renderApp(api, overviewPath());
    await screen.findByRole('button', { name: 'webhooks' });

    // DATABASE_URL is present everywhere: no difference, hidden by default.
    expect(screen.queryByText('DATABASE_URL')).not.toBeInTheDocument();
    // FEATURE_FLAGS differs (missing in prod) and stays.
    expect(screen.getByText('FEATURE_FLAGS')).toBeInTheDocument();
    expect(screen.getByText('STRIPE_KEY')).toBeInTheDocument();

    const overview = api.find('GET', overviewUrl);
    expect(overview).toHaveLength(1);
    expect(overview[0].query.get('path')).toBe('/');
  });

  it('tells present, missing and no access apart without colour', async () => {
    const api = seeded();
    renderApp(api, overviewPath());
    const row = (await screen.findByText('FEATURE_FLAGS')).closest('tr')!;

    // Present: an icon-only control naming the key and the environment.
    expect(
      within(row).getByRole('link', { name: 'Open FEATURE_FLAGS in Development' }),
    ).toBeInTheDocument();
    // Missing: a button, distinct text and an icon.
    expect(
      within(row).getByRole('link', { name: 'Add FEATURE_FLAGS in Production' }),
    ).toBeInTheDocument();
    expect(within(row).getByText('Missing')).toBeInTheDocument();

    // No access in production specifically: plain text, not a link, and not
    // the word "Missing" — even though the same key is a link in the other
    // two columns of the very same row.
    const stripeRow = screen.getByText('STRIPE_KEY').closest('tr')!;
    expect(within(stripeRow).getByText('No access')).toBeInTheDocument();
    expect(
      within(stripeRow).queryByRole('link', { name: /STRIPE_KEY in Production/ }),
    ).not.toBeInTheDocument();
    expect(within(stripeRow).getAllByRole('link', { name: /STRIPE_KEY/ })).toHaveLength(2);
  });

  it('turning off "Only show differences" reveals identical rows too', async () => {
    const api = seeded();
    renderApp(api, overviewPath());
    await screen.findByText('FEATURE_FLAGS');
    expect(screen.queryByText('DATABASE_URL')).not.toBeInTheDocument();

    const user = userEvent.setup();
    await user.click(screen.getByRole('switch', { name: 'Only show differences' }));
    expect(await screen.findByText('DATABASE_URL')).toBeInTheDocument();
  });

  it('never asks for a value from this page', async () => {
    const api = seeded();
    renderApp(api, overviewPath());
    await screen.findByText('FEATURE_FLAGS');
    // A GET to one secret's own address is how a value is fetched (D07: names
    // only cross in the overview call); none of those happen just by viewing.
    expect(api.calls.some((c) => /\/secrets\/[^/]+$/.test(c.path))).toBe(false);
  });

  it('a folder row counts secrets per environment, folder rows first', async () => {
    const api = seeded();
    renderApp(api, overviewPath());
    const folderRow = (await screen.findByRole('button', { name: 'webhooks' })).closest('tr')!;
    const cells = within(folderRow).getAllByRole('cell');
    // Development, Staging, Production, in that order: 2, 2, 1.
    expect(cells[1]).toHaveTextContent('2');
    expect(cells[2]).toHaveTextContent('2');
    expect(cells[3]).toHaveTextContent('1');

    const rows = screen.getAllByRole('row');
    const bodyRows = rows.slice(1); // past the header row
    expect(bodyRows[0]).toHaveTextContent('webhooks');
  });

  it('opens a folder from its row, and the breadcrumb leads back out', async () => {
    const api = seeded();
    renderApp(api, overviewPath());
    const user = userEvent.setup();
    await user.click(await screen.findByRole('button', { name: 'webhooks' }));

    // CLIENT_ID is present everywhere and stays hidden; API_KEY differs (no prod) and shows.
    await screen.findByText('API_KEY');
    expect(screen.queryByText('CLIENT_ID')).not.toBeInTheDocument();
    expect(screen.queryByText('FEATURE_FLAGS')).not.toBeInTheDocument();
    const overview = api.find('GET', overviewUrl);
    expect(overview.at(-1)?.query.get('path')).toBe('/webhooks');

    await user.click(screen.getByRole('button', { name: '/' }));
    // Back at the root: its answer was already cached, so this is content,
    // not a fresh request.
    await screen.findByText('FEATURE_FLAGS');
    expect(screen.getByRole('button', { name: 'webhooks' })).toBeInTheDocument();
    expect(screen.queryByText('API_KEY')).not.toBeInTheDocument();
  });

  it('a present key links to it in that environment', async () => {
    const api = seeded();
    renderApp(api, overviewPath());
    const row = (await screen.findByText('FEATURE_FLAGS')).closest('tr')!;
    const link = within(row).getByRole('link', { name: 'Open FEATURE_FLAGS in Development' });
    expect(link).toHaveAttribute('href', `${secretsPath('homelab')}?key=FEATURE_FLAGS&keyEnv=dev`);
  });

  it('a missing key links to the add panel, prefilled, when the caller may create one', async () => {
    const api = seeded();
    renderApp(api, overviewPath());
    const row = (await screen.findByText('FEATURE_FLAGS')).closest('tr')!;
    const link = within(row).getByRole('link', { name: 'Add FEATURE_FLAGS in Production' });
    expect(link).toHaveAttribute('href', `${secretsPath('homelab')}?key=FEATURE_FLAGS&keyEnv=prod`);
  });

  it('a missing key is plain text, not a control, without create permission', async () => {
    const api = seeded();
    // Read-only everywhere: FEATURE_FLAGS still opens where it exists, but
    // production, where it is missing, offers no way to add it.
    api.permissions = [{ subject: 'secrets', action: ['describeSecret', 'readValue'] }];
    renderApp(api, overviewPath());
    const row = (await screen.findByText('FEATURE_FLAGS')).closest('tr')!;
    expect(within(row).getByText('Missing')).toBeInTheDocument();
    expect(
      within(row).queryByRole('link', { name: 'Add FEATURE_FLAGS in Production' }),
    ).not.toBeInTheDocument();
  });

  it('marks a whole environment the caller cannot describe', async () => {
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
    renderApp(api, overviewPath());
    await screen.findByText('FEATURE_FLAGS');
    expect(screen.getByText('No access to Production')).toBeInTheDocument();
  });

  it('shows the default error screen when the grid fails to load', async () => {
    const api = seeded();
    api.fails('GET', overviewUrl, 403, 'permission_denied');
    renderApp(api, overviewPath());

    expect(await screen.findByRole('alert')).toHaveTextContent('You are not allowed to do that.');
    expect(screen.getByRole('button', { name: 'Try again' })).toBeInTheDocument();
  });
});
