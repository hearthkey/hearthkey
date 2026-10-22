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
  roleList: [
    {
      slug: 'deployer',
      name: 'Deployer',
      permissions: [{ subject: 'secrets', action: ['describeSecret', 'readValue'] }],
    },
  ],
  ...over,
});

function setUp(options: FakeOrganizationsOptions = {}) {
  const api = fakeApi({ signedIn: true });
  const orgs = fakeOrganizations(api, { organizations: [acme()], ...options });
  return { api, orgs };
}

describe("an organization's roles", () => {
  it('lists its own three roles by their names, then its custom roles', async () => {
    const { api } = setUp();
    renderApp(api, '/admin/organizations/acme?tab=roles');
    const table = await screen.findByRole('table');
    const names = within(table)
      .getAllByRole('link')
      .map((link) => link.textContent);
    expect(names).toEqual(['Admin', 'Member', 'No access', 'Deployer']);
    expect(api.find('GET', '/api/v1/organizations/acme/roles').length).toBeGreaterThan(0);
    // Its own roles are no start for a project role, and none is hidden here.
    const user = userEvent.setup();
    expect(
      within(screen.getByRole('link', { name: 'Member' }).closest('tr')!).queryByRole('button'),
    ).not.toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Actions for Deployer' }));
    await screen.findByRole('menu');
    expect(screen.queryByRole('menuitem', { name: /Hide/ })).not.toBeInTheDocument();
  });

  it('makes a custom role and opens it in the editor', async () => {
    const { api } = setUp();
    const app = renderApp(api, '/admin/organizations/acme?tab=roles');
    await screen.findByRole('table');
    const user = userEvent.setup();
    await user.click(screen.getByRole('button', { name: 'New role' }));
    const dialog = await screen.findByRole('dialog');
    await user.type(within(dialog).getByLabelText(/^Name/), 'Auditor');
    await user.click(within(dialog).getByRole('button', { name: /Create/ }));
    await waitFor(() =>
      expect(app.location().pathname).toBe('/admin/organizations/acme/roles/auditor'),
    );
    expect(api.find('POST', '/api/v1/organizations/acme/roles')[0]!.body).toMatchObject({
      name: 'Auditor',
      slug: 'auditor',
      permissions: [],
    });
  });

  it('edits a custom role in the project grammar and saves it', async () => {
    const { api } = setUp();
    renderApp(api, '/admin/organizations/acme/roles/deployer');
    await screen.findByRole('heading', { name: 'Deployer', level: 1 });
    const user = userEvent.setup();
    const name = screen.getByLabelText('Name');
    await user.clear(name);
    await user.type(name, 'Deployers');
    await user.click(screen.getByRole('button', { name: 'Save role' }));
    await waitFor(() =>
      expect(api.find('PATCH', '/api/v1/organizations/acme/roles/deployer')[0]!.body).toMatchObject(
        { name: 'Deployers' },
      ),
    );
    // The way back is the organization's Roles tab.
    expect(screen.getByText('Acme')).toBeInTheDocument();
  });

  it('shows its own roles read-only, saying what they are for', async () => {
    const { api } = setUp();
    renderApp(api, '/admin/organizations/acme/roles/member');
    await screen.findByRole('heading', { name: 'Member', level: 1 });
    expect(screen.getByText(/never inside its projects/)).toBeInTheDocument();
    expect(screen.getByLabelText('Name')).toBeDisabled();
    expect(
      screen.queryByRole('button', { name: 'Duplicate as custom role' }),
    ).not.toBeInTheDocument();
  });

  it('turns making and changing roles off once the licence lapses, and keeps deleting', async () => {
    const { api } = setUp({ license: { ...communityLicense(), state: 'lapsed' } });
    renderApp(api, '/admin/organizations/acme?tab=roles');
    await screen.findByRole('table');
    expect(screen.getByRole('button', { name: 'New role' })).toBeDisabled();
    const user = userEvent.setup();
    await user.click(screen.getByRole('button', { name: 'Actions for Deployer' }));
    expect(await screen.findByRole('menuitem', { name: 'Delete' })).toBeInTheDocument();
    expect(
      screen.queryByRole('menuitem', { name: 'Duplicate as custom role' }),
    ).not.toBeInTheDocument();
  });
});

describe("an organization's roles under the pseudolocale", () => {
  beforeAll(() => overwriteGetLocale(() => 'en-XA'));
  afterAll(() => overwriteGetLocale(() => 'en'));

  it('renders the roles tab from the catalogue', async () => {
    const { api } = setUp();
    renderApp(api, '/admin/organizations/acme?tab=roles');
    await screen.findByRole('table');
    expectNoEnglish();
  });

  it('renders the role editor from the catalogue', async () => {
    const { api } = setUp();
    renderApp(api, '/admin/organizations/acme/roles/deployer');
    await screen.findByRole('heading', { name: 'Deployer', level: 1 });
    expectNoEnglish();
  });
});
