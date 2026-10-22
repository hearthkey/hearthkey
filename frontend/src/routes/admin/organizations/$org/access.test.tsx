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
  users: [
    { id: 'u1', email: 'admin@example.com', firstName: 'Ada', lastName: 'Lovelace' },
    { id: 'u-wile', email: 'wile@acme.example', firstName: 'Wile', lastName: 'Coyote' },
  ],
  identities: [{ id: 'i-ci', name: 'ci-runner' }],
  roleList: [{ slug: 'deployer', name: 'Deployer' }],
  memberships: [
    { id: 'om-ada', type: 'user', subjectId: 'u1', roles: [{ role: 'admin' }] },
    {
      id: 'om-wile',
      type: 'user',
      subjectId: 'u-wile',
      roles: [{ role: 'member' }],
      projectRoles: [{ role: 'viewer' }],
    },
  ],
  ...over,
});

async function openAccess(
  options: FakeOrganizationsOptions = {},
  path = '/admin/organizations/acme?tab=access',
  ready: RegExp = /Wile Coyote/,
) {
  const api = fakeApi({ signedIn: true });
  const orgs = fakeOrganizations(api, { organizations: [acme()], ...options });
  const app = renderApp(api, path);
  await screen.findByRole('cell', { name: ready });
  return { api, orgs, app };
}

const rowOf = (name: string) => screen.getByRole('cell', { name: new RegExp(name) }).closest('tr')!;

describe("an organization's access", () => {
  it("lists its members with the organization's role names and their project roles", async () => {
    const { api } = await openAccess();
    expect(api.find('GET', '/api/v1/organizations/acme/memberships').length).toBeGreaterThan(0);
    const wile = rowOf('Wile Coyote');
    // The organization's "member" is a Member, not the project role of that slug.
    expect(within(wile).getByText('Member')).toBeInTheDocument();
    expect(within(wile).queryByText('Developer')).not.toBeInTheDocument();
    expect(within(wile).getByText('Viewer')).toBeInTheDocument();
    expect(screen.getByRole('columnheader', { name: 'Project roles' })).toBeInTheDocument();
  });

  it('gives a member project roles in every project the organization owns', async () => {
    const { api } = await openAccess();
    const user = userEvent.setup();
    await user.click(within(rowOf('Wile Coyote')).getByRole('button', { name: /^Actions for/ }));
    await user.click(await screen.findByRole('menuitem', { name: 'Project roles…' }));
    const dialog = await screen.findByRole('dialog');
    await user.type(within(dialog).getByRole('combobox', { name: 'Project roles' }), 'Deployer');
    await user.click(await screen.findByRole('option', { name: 'Deployer' }));
    await user.click(within(dialog).getByRole('button', { name: 'Save' }));
    await waitFor(() =>
      expect(api.find('PATCH', '/api/v1/organizations/acme/memberships/om-wile')[0]!.body).toEqual({
        projectRoles: [{ role: 'viewer' }, { role: 'custom', customRoleId: 'r-deployer' }],
      }),
    );
  });

  it('grants a privilege at the organization: making projects', async () => {
    const { api } = await openAccess();
    const user = userEvent.setup();
    await user.click(within(rowOf('Wile Coyote')).getByRole('button', { name: /^Actions for/ }));
    await user.click(await screen.findByRole('menuitem', { name: 'Additional privileges' }));
    const sheet = await screen.findByRole('dialog');
    await user.type(within(sheet).getByLabelText(/^Name/), 'makes-projects');
    expect(within(sheet).getByRole('checkbox', { name: 'Projects' })).toBeChecked();
    await user.click(within(sheet).getByRole('button', { name: 'Add privilege' }));
    await waitFor(() =>
      expect(
        api.find('POST', '/api/v1/organizations/acme/memberships/om-wile/privileges')[0]!.body,
      ).toEqual({
        slug: 'makes-projects',
        permissions: [{ subject: 'project', action: ['create'] }],
        target: 'scope',
      }),
    );
    // The new privilege lists with where it applies, beside the form's own choice.
    await waitFor(() => expect(within(sheet).getAllByText('In the organization')).toHaveLength(2));
  });

  it('explains what a member may do at the organization', async () => {
    const { api } = await openAccess();
    const user = userEvent.setup();
    await user.click(within(rowOf('Wile Coyote')).getByRole('button', { name: /^Actions for/ }));
    await user.click(await screen.findByRole('menuitem', { name: 'Effective access' }));
    const sheet = await screen.findByRole('dialog');
    await user.click(within(sheet).getByRole('button', { name: 'Check' }));
    expect(await within(sheet).findByText('Allowed')).toBeInTheDocument();
    expect(api.find('POST', '/api/v1/organizations/acme/permissions:check')[0]!.body).toEqual({
      subject: { type: 'user', id: 'u-wile' },
      on: 'organization',
      action: 'read',
    });
  });

  it('adds one of its identities with an organization role', async () => {
    const { api } = await openAccess(
      {
        organizations: [
          acme({
            memberships: [
              { id: 'om-ada', type: 'user', subjectId: 'u1', roles: [{ role: 'admin' }] },
            ],
          }),
        ],
      },
      '/admin/organizations/acme?tab=access&kind=identities',
      /./,
    );
    const user = userEvent.setup();
    await user.click(await screen.findByRole('button', { name: 'Add identity' }));
    const dialog = await screen.findByRole('dialog');
    await user.type(within(dialog).getByRole('combobox', { name: /^Identity/ }), 'ci');
    await user.click(await screen.findByRole('option', { name: 'ci-runner' }));
    await user.type(within(dialog).getByRole('combobox', { name: 'Roles' }), 'Member');
    await user.click(await screen.findByRole('option', { name: 'Member' }));
    await user.click(within(dialog).getByRole('button', { name: 'Add to organization' }));
    await waitFor(() =>
      expect(api.find('POST', '/api/v1/organizations/acme/memberships')[0]!.body).toEqual({
        subject: { type: 'identity', id: 'i-ci' },
        roles: [{ role: 'member' }],
      }),
    );
  });

  it('keeps the last admin, saying why', async () => {
    await openAccess();
    const user = userEvent.setup();
    await user.click(within(rowOf('Ada Lovelace')).getByRole('button', { name: /^Actions for/ }));
    expect(await screen.findByRole('menuitem', { name: 'Remove' })).toHaveAttribute(
      'aria-disabled',
      'true',
    );
    expect(
      screen.getByText(
        'An organization keeps at least one administrator. Give someone else the Admin role first.',
      ),
    ).toBeInTheDocument();
  });

  it('turns adding off once the licence lapses, and keeps removing', async () => {
    const { api } = await openAccess({ license: { ...communityLicense(), state: 'lapsed' } });
    expect(screen.getByRole('button', { name: 'Add user' })).toBeDisabled();
    const user = userEvent.setup();
    await user.click(within(rowOf('Wile Coyote')).getByRole('button', { name: /^Actions for/ }));
    await screen.findByRole('menu');
    expect(screen.queryByRole('menuitem', { name: 'Grant temporarily' })).not.toBeInTheDocument();
    await user.click(screen.getByRole('menuitem', { name: 'Remove' }));
    const confirm = await screen.findByRole('alertdialog');
    await user.click(within(confirm).getByRole('button', { name: 'Remove' }));
    await waitFor(() =>
      expect(api.find('DELETE', '/api/v1/organizations/acme/memberships/om-wile')).toHaveLength(1),
    );
  });

  it('asks an instance admin who has not joined to join first', async () => {
    const api = fakeApi({ signedIn: true });
    fakeOrganizations(api, { organizations: [acme({ roles: [] })] });
    renderApp(api, '/admin/organizations/acme?tab=access');
    expect(await screen.findByText(/As an instance admin you can join it/)).toBeInTheDocument();
    expect(api.find('GET', '/api/v1/organizations/acme/memberships')).toHaveLength(0);
  });
});

describe("an organization's access under the pseudolocale", () => {
  beforeAll(() => overwriteGetLocale(() => 'en-XA'));
  afterAll(() => overwriteGetLocale(() => 'en'));

  it('renders the members and their project roles from the catalogue', async () => {
    const api = fakeApi({ signedIn: true });
    fakeOrganizations(api, { organizations: [acme()] });
    renderApp(api, '/admin/organizations/acme?tab=access');
    await screen.findByRole('cell', { name: /Wile Coyote/ });
    expectNoEnglish();
  });
});
