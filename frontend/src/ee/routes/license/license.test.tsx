// @vitest-environment jsdom
import { afterAll, beforeAll, describe, expect, it } from 'vitest';
import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { overwriteGetLocale } from '@/paraglide/runtime';
import { fakeApi, renderApp, storedText } from '@/test/harness';
import { expectNoEnglish } from '@/test/pseudolocale';
import { communityLicense, fakeEnterprise } from '@/ee/test/fake';
import type { FakeEnterpriseOptions } from '@/ee/test/fake';

function setUp(options: FakeEnterpriseOptions = {}, instanceRole: 'admin' | 'member' = 'admin') {
  const api = fakeApi({ signedIn: true, session: { instanceRole } });
  const ent = fakeEnterprise(api, options);
  return { api, ent };
}

async function openPage(options: FakeEnterpriseOptions = {}) {
  const { api, ent } = setUp(options);
  const app = renderApp(api, '/admin/license');
  await screen.findByRole('heading', { name: 'Licence', level: 1 });
  return { api, ent, app };
}

describe('the licence page', () => {
  it('shows the lease, the features and what the last check-in sent', async () => {
    await openPage();
    expect(screen.getByText('Licensed')).toBeInTheDocument();
    expect(screen.getByText('lic_acme_2026')).toBeInTheDocument();
    expect(screen.getByText('On')).toBeInTheDocument();
    expect(screen.getByText('Succeeded')).toBeInTheDocument();
    expect(screen.getByText('7f0c2c1e-0000-4000-8000-000000000001')).toHaveAttribute('dir', 'ltr');
    const counts = screen.getByRole('heading', { name: 'What it sent' }).parentElement!;
    expect(within(counts).getByText('Active people').nextElementSibling).toHaveTextContent('12');
    expect(within(counts).getByText('Machine identities').nextElementSibling).toHaveTextContent(
      '3',
    );
  });

  it('checks in on demand and shows the answer', async () => {
    const { api } = await openPage();
    const user = userEvent.setup();
    await user.click(screen.getByRole('button', { name: 'Check in now' }));
    await waitFor(() =>
      expect(api.find('POST', '/api/v1/instance/license:check-in')).toHaveLength(1),
    );
    // The organization list's banner and /status's features are read again.
    await waitFor(() => expect(api.find('GET', '/api/v1/status').length).toBeGreaterThan(1));
  });

  it('says why a check-in failed, and reads the attempt that was recorded', async () => {
    const { api } = await openPage();
    api.fails('POST', '/api/v1/instance/license:check-in', 502, 'license_service_unreachable');
    const user = userEvent.setup();
    await user.click(screen.getByRole('button', { name: 'Check in now' }));
    expect(
      await screen.findByText('The licence service could not be reached. Try again later.'),
    ).toBeInTheDocument();
    await waitFor(() => expect(api.find('GET', '/api/v1/instance/license').length).toBe(2));
  });

  it('enters a key, checks it at once, and keeps it nowhere in the browser', async () => {
    const { api } = await openPage({ license: communityLicense() });
    expect(screen.getByText('No licence')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Check in now' })).toBeDisabled();
    const user = userEvent.setup();
    await user.type(screen.getByLabelText('Licence key'), 'hk_lic_secret');
    await user.click(screen.getByRole('button', { name: 'Save key' }));
    await screen.findByText('Licensed');
    expect(api.find('PUT', '/api/v1/instance/license')[0]!.body).toEqual({ key: 'hk_lic_secret' });
    expect(screen.getByLabelText('Replace the licence key')).toHaveValue('');
    expect(storedText()).not.toContain('hk_lic_secret');
  });

  it("refuses a key the service does not know, in the service's words", async () => {
    await openPage({ license: communityLicense() });
    const user = userEvent.setup();
    await user.type(screen.getByLabelText('Licence key'), 'nonsense');
    await user.click(screen.getByRole('button', { name: 'Save key' }));
    expect(await screen.findByText('That licence key is not valid.')).toBeInTheDocument();
  });

  it('removes the key after asking, and says organizations are frozen, not gone', async () => {
    const { api } = await openPage({
      organizations: [{ id: 'org-acme', slug: 'acme', name: 'Acme', roles: ['admin'] }],
    });
    const user = userEvent.setup();
    await user.click(screen.getByRole('button', { name: 'Remove key' }));
    const dialog = await screen.findByRole('alertdialog');
    expect(within(dialog).getByText(/Organizations keep working/)).toBeInTheDocument();
    await user.click(within(dialog).getByRole('button', { name: 'Remove key' }));
    await screen.findByText('Lapsed');
    expect(api.find('DELETE', '/api/v1/instance/license')).toHaveLength(1);
  });

  it('shows a key set by the environment and offers no way to change it', async () => {
    await openPage({ license: { source: 'environment' } });
    expect(screen.getByText('HEARTHKEY_LICENSE_KEY')).toBeInTheDocument();
    expect(screen.queryByLabelText(/licence key/i)).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Remove key' })).not.toBeInTheDocument();
  });

  it('is in the navigation for instance admins, in every edition', async () => {
    const { api } = setUp({ license: communityLicense() });
    renderApp(api, '/');
    const nav = await screen.findByRole('navigation', { name: 'Sections' });
    expect(await within(nav).findByRole('link', { name: 'Licence' })).toHaveAttribute(
      'href',
      '/admin/license',
    );
  });

  it('sends anyone else home', async () => {
    const { api } = setUp({}, 'member');
    const app = renderApp(api, '/admin/license');
    await waitFor(() => expect(app.location().pathname).toBe('/'));
    expect(api.find('GET', '/api/v1/instance/license')).toHaveLength(0);
  });
});

describe('the licence page under the pseudolocale', () => {
  beforeAll(() => overwriteGetLocale(() => 'en-XA'));
  afterAll(() => overwriteGetLocale(() => 'en'));

  it('shows no English sentence, in grace and with a key set by the environment', async () => {
    const { api } = setUp({
      license: {
        state: 'grace',
        source: 'environment',
        graceEndsAt: '2026-10-12T09:00:00.000Z',
        lastCheckIn: {
          at: '2026-09-12T09:00:00.000Z',
          outcome: 'unreachable',
          errorCode: 'license_service_unreachable',
          counts: { organizations: 1, activePeople: 4, identities: 0 },
        },
      },
    });
    renderApp(api, '/admin/license');
    await screen.findByRole('heading', { name: /^\[/, level: 1 });
    expectNoEnglish();
  });
});
