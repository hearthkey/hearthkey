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
  users: [{ id: 'u-wile', email: 'wile@acme.example', firstName: 'Wile', lastName: 'Coyote' }],
  identities: [{ id: 'i-ci', name: 'ci-runner' }],
  groups: [{ id: 'g-ops', slug: 'ops', name: 'Ops', members: ['u-wile'] }],
  ...over,
});

async function openGroups(
  path = '/admin/organizations/acme?tab=groups',
  options: FakeOrganizationsOptions = {},
) {
  const api = fakeApi({ signedIn: true });
  const orgs = fakeOrganizations(api, { organizations: [acme()], ...options });
  const app = renderApp(api, path);
  await screen.findByRole('navigation', { name: 'Groups' });
  return { api, orgs, app };
}

describe("an organization's groups", () => {
  it('lists the groups it owns and opens one by the address', async () => {
    const { api, app } = await openGroups();
    expect(api.find('GET', '/api/v1/organizations/acme/groups').length).toBeGreaterThan(0);
    expect(api.find('GET', '/api/v1/groups')).toHaveLength(0);
    expect(screen.getByText('Select a group to see its members.')).toBeInTheDocument();
    const user = userEvent.setup();
    await user.click(screen.getByRole('link', { name: /Ops/ }));
    await screen.findByRole('heading', { name: 'Members 1' });
    expect(app.location().search).toMatchObject({ tab: 'groups', group: 'ops' });
    expect(screen.getByText('Wile Coyote')).toBeInTheDocument();
    // An organization's group holds no instance role.
    expect(screen.queryByText('Instance role')).not.toBeInTheDocument();
    // The page keeps its own path in the header.
    expect(screen.getByRole('heading', { name: 'Acme', level: 1 })).toBeInTheDocument();
  });

  it('makes a group the organization owns and opens it', async () => {
    const { api, app } = await openGroups();
    const user = userEvent.setup();
    await user.click(screen.getByRole('button', { name: 'New group' }));
    const dialog = await screen.findByRole('dialog');
    await user.type(within(dialog).getByLabelText('Name'), 'Platform');
    await user.click(within(dialog).getByRole('button', { name: 'Create group' }));
    await waitFor(() => expect(app.location().search).toMatchObject({ group: 'platform' }));
    expect(api.find('POST', '/api/v1/organizations/acme/groups')[0]!.body).toMatchObject({
      name: 'Platform',
      slug: 'platform',
    });
  });

  it('adds one of its identities as a member', async () => {
    const { api } = await openGroups('/admin/organizations/acme?tab=groups&group=ops');
    await screen.findByRole('heading', { name: 'Members 1' });
    const user = userEvent.setup();
    await user.click(screen.getByRole('button', { name: 'Add' }));
    const dialog = await screen.findByRole('dialog');
    const row = (await within(dialog).findByText('ci-runner')).closest('li')!;
    await user.click(within(row).getByRole('button', { name: 'Add' }));
    await waitFor(() =>
      expect(api.find('POST', '/api/v1/organizations/acme/groups/g-ops/members')[0]!.body).toEqual({
        subject: { type: 'identity', id: 'i-ci' },
      }),
    );
    expect(api.find('GET', '/api/v1/organizations/acme/identities').length).toBeGreaterThan(0);
  });

  it('turns making a group off once the licence lapses, and keeps deleting one', async () => {
    await openGroups('/admin/organizations/acme?tab=groups&group=ops', {
      license: { ...communityLicense(), state: 'lapsed' },
    });
    await screen.findByRole('heading', { name: 'Members 1' });
    expect(screen.getByRole('button', { name: 'New group' })).toBeDisabled();
    expect(screen.getAllByText('Needs an enterprise licence').length).toBeGreaterThan(0);
    expect(screen.getByRole('button', { name: 'Delete' })).toBeEnabled();
  });
});

describe("an organization's groups under the pseudolocale", () => {
  beforeAll(() => overwriteGetLocale(() => 'en-XA'));
  afterAll(() => overwriteGetLocale(() => 'en'));

  it('renders the list and a group from the catalogue', async () => {
    const api = fakeApi({ signedIn: true });
    fakeOrganizations(api, { organizations: [acme()] });
    renderApp(api, '/admin/organizations/acme?tab=groups&group=ops');
    await screen.findByText('Wile Coyote');
    expectNoEnglish();
  });
});
