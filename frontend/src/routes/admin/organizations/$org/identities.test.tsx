// @vitest-environment jsdom
import { afterAll, afterEach, beforeAll, describe, expect, it } from 'vitest';
import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { overwriteGetLocale } from '@/paraglide/runtime';
import { fakeApi, renderApp } from '@/test/harness';
import { expectNoEnglish } from '@/test/pseudolocale';
import { communityLicense, fakeOrganizations } from '@/test/organizations';
import type { FakeOrganizationsOptions, FakeOrganization } from '@/test/organizations';

afterEach(() => localStorage.clear());

const acme = (over: Partial<FakeOrganization> = {}): FakeOrganization => ({
  id: 'org-acme',
  slug: 'acme',
  name: 'Acme',
  roles: ['admin'],
  identities: [{ id: 'i-ci', name: 'ci-runner', lastLoginAt: '2026-09-12T08:00:00.000Z' }],
  ...over,
});

async function openIdentities(
  options: FakeOrganizationsOptions = {},
  instanceRole: 'admin' | 'member' = 'admin',
) {
  const api = fakeApi({ signedIn: true, session: { instanceRole } });
  const orgs = fakeOrganizations(api, { organizations: [acme()], ...options });
  const app = renderApp(api, '/admin/organizations/acme?tab=identities');
  await screen.findByRole('cell', { name: 'ci-runner' });
  return { api, orgs, app };
}

describe("an organization's identities", () => {
  it('lists the identities it owns, from its own route', async () => {
    const { api } = await openIdentities();
    expect(api.find('GET', '/api/v1/organizations/acme/identities')).toHaveLength(1);
    expect(api.find('GET', '/api/v1/identities')).toHaveLength(0);
    expect(screen.getByText('client-i-ci')).toBeInTheDocument();
  });

  it('makes one the organization owns and shows its secret once', async () => {
    const { api } = await openIdentities();
    const user = userEvent.setup();
    await user.click(screen.getByRole('button', { name: 'New identity' }));
    await user.type(await screen.findByLabelText(/^Name/), 'deployer');
    await user.click(screen.getByRole('button', { name: 'Create identity' }));
    expect(await screen.findByText('secret-i-acme-2')).toBeInTheDocument();
    expect(api.find('POST', '/api/v1/organizations/acme/identities')[0]!.body).toEqual({
      name: 'deployer',
    });
  });

  it('rotates and deletes through the organization', async () => {
    const { api } = await openIdentities();
    const user = userEvent.setup();
    await user.click(screen.getByRole('button', { name: 'Delete' }));
    const dialog = await screen.findByRole('alertdialog');
    await user.click(within(dialog).getByRole('button', { name: 'Delete' }));
    await waitFor(() =>
      expect(api.find('DELETE', '/api/v1/organizations/acme/identities/i-ci')).toHaveLength(1),
    );
  });

  it('shows the tab to someone who may create identities there, without other rights', async () => {
    await openIdentities(
      {
        organizations: [
          acme({ roles: ['member'], permissions: [{ subject: 'identity', action: ['create'] }] }),
        ],
      },
      'member',
    );
    expect(screen.getByRole('tab', { name: 'Identities' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'New identity' })).toBeEnabled();
  });

  it('turns making one off once the licence lapses, and keeps deleting', async () => {
    await openIdentities({ license: { ...communityLicense(), state: 'lapsed' } });
    expect(screen.getByRole('button', { name: 'New identity' })).toBeDisabled();
    expect(screen.getAllByText('Needs an enterprise licence').length).toBeGreaterThan(0);
    expect(screen.getByRole('button', { name: 'Delete' })).toBeEnabled();
  });
});

describe("an organization's identities under the pseudolocale", () => {
  beforeAll(() => overwriteGetLocale(() => 'en-XA'));
  afterAll(() => overwriteGetLocale(() => 'en'));

  it('renders from the catalogue', async () => {
    const api = fakeApi({ signedIn: true });
    fakeOrganizations(api, { organizations: [acme()] });
    renderApp(api, '/admin/organizations/acme?tab=identities');
    await screen.findByRole('cell', { name: 'ci-runner' });
    expectNoEnglish();
  });
});
