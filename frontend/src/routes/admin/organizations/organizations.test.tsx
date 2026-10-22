// @vitest-environment jsdom
import { afterAll, afterEach, beforeAll, describe, expect, it } from 'vitest';
import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { overwriteGetLocale } from '@/paraglide/runtime';
import { fakeApi, renderApp } from '@/test/harness';
import type { FakeApi } from '@/test/harness';
import { expectNoEnglish } from '@/test/pseudolocale';
import { communityLicense, fakeOrganizations } from '@/test/organizations';
import type { FakeOrganizationsOptions, FakeOrganization } from '@/test/organizations';

afterEach(() => localStorage.clear());

const acme = (over: Partial<FakeOrganization> = {}): FakeOrganization => ({
  id: 'org-acme',
  slug: 'acme',
  name: 'Acme',
  description: 'The platform team',
  roles: ['admin'],
  projects: ['payments'],
  admins: [
    {
      id: 'u1',
      email: 'admin@example.com',
      name: 'Ada Lovelace',
      photoUrl: null,
      status: 'active',
    },
  ],
  ...over,
});

/** A project the organization owns, beside the open fake's own `homelab`. */
function withPayments(api: FakeApi) {
  api.projects.push({
    ...api.projects[0]!,
    id: 'p-payments',
    slug: 'payments',
    name: 'Payments',
    roles: ['admin'],
  });
}

function setUp(options: FakeOrganizationsOptions = {}, instanceRole: 'admin' | 'member' = 'admin') {
  const api = fakeApi({ signedIn: true, session: { instanceRole } });
  withPayments(api);
  const orgs = fakeOrganizations(api, { organizations: [acme()], ...options });
  return { api, orgs };
}

async function sidebar() {
  return screen.findByRole('navigation', { name: 'Sections' });
}

describe('the Organizations entry', () => {
  it('takes an instance admin to the list while the feature is licensed', async () => {
    const { api } = setUp({ organizations: [] });
    renderApp(api, '/');
    const nav = await sidebar();
    expect(await within(nav).findByRole('link', { name: 'Organizations' })).toHaveAttribute(
      'href',
      '/admin/organizations',
    );
  });

  it('takes someone in one organization straight to it, and shows no instance pages', async () => {
    const { api } = setUp({ organizations: [acme({ roles: ['member'] })] }, 'member');
    renderApp(api, '/');
    const nav = await sidebar();
    expect(await within(nav).findByRole('link', { name: 'Acme' })).toHaveAttribute(
      'href',
      '/admin/organizations/acme',
    );
    expect(within(nav).queryByRole('link', { name: 'Users' })).not.toBeInTheDocument();
    expect(within(nav).queryByRole('link', { name: 'Licence' })).not.toBeInTheDocument();
  });

  it('is absent for someone in none, on a community server', async () => {
    const { api } = setUp({ organizations: [], license: communityLicense() }, 'member');
    renderApp(api, '/');
    const nav = await sidebar();
    await within(nav).findByRole('link', { name: 'Projects' });
    expect(within(nav).queryByRole('link', { name: 'Organizations' })).not.toBeInTheDocument();
  });

  it('stays for an instance admin once the licence lapses, while organizations exist', async () => {
    const { api } = setUp({ license: { ...communityLicense(), state: 'lapsed' } });
    renderApp(api, '/');
    const nav = await sidebar();
    expect(await within(nav).findByRole('link', { name: 'Organizations' })).toBeInTheDocument();
    expect(api.find('GET', '/api/v1/organizations')[0]!.query.get('all')).toBe('true');
  });
});

async function openList(
  options: FakeOrganizationsOptions = {},
  role: 'admin' | 'member' = 'admin',
) {
  const { api, orgs } = setUp(options, role);
  const app = renderApp(api, '/admin/organizations');
  await screen.findByRole('heading', { name: 'Organizations', level: 1 });
  return { api, orgs, app };
}

describe('the organization list', () => {
  it('shows an instance admin every organization, deleted ones and their admins too', async () => {
    const { api } = await openList({
      organizations: [
        acme(),
        { id: 'org-old', slug: 'old', name: 'Old Co', deleted: true, roles: [] },
      ],
    });
    expect(api.find('GET', '/api/v1/organizations').at(-1)!.query.get('all')).toBe('true');
    const row = screen.getByRole('link', { name: 'Acme' }).closest('tr')!;
    expect(within(row).getByText('Admin')).toBeInTheDocument();
    expect(within(row).getByText('Ada Lovelace')).toBeInTheDocument();
    const old = screen.getByText('Old Co').closest('tr')!;
    expect(within(old).getByText('Deleted')).toBeInTheDocument();
    expect(within(old).queryByRole('link')).not.toBeInTheDocument();
  });

  it('restores and purges a deleted one', async () => {
    const { api } = await openList({
      organizations: [{ id: 'org-old', slug: 'old', name: 'Old Co', deleted: true, roles: [] }],
    });
    const user = userEvent.setup();
    await user.click(screen.getByRole('button', { name: 'Actions for Old Co' }));
    await user.click(await screen.findByRole('menuitem', { name: 'Purge' }));
    const dialog = await screen.findByRole('alertdialog');
    const purge = within(dialog).getByRole('button', { name: 'Purge' });
    expect(purge).toBeDisabled();
    await user.type(within(dialog).getByRole('textbox'), 'old');
    await user.click(purge);
    await waitFor(() =>
      expect(api.find('POST', '/api/v1/organizations/org-old:purge')).toHaveLength(1),
    );
    expect(api.find('POST', '/api/v1/organizations/org-old:purge')[0]!.query.get('confirm')).toBe(
      'old',
    );
    await screen.findByText('No organizations yet.');
  });

  it('lets an instance admin join one they are not in, and opens it', async () => {
    const { api, app } = await openList({ organizations: [acme({ roles: [] })] });
    const user = userEvent.setup();
    await user.click(screen.getByRole('button', { name: 'Actions for Acme' }));
    await user.click(await screen.findByRole('menuitem', { name: 'Join as admin' }));
    const dialog = await screen.findByRole('alertdialog');
    expect(within(dialog).getByText(/This is recorded/)).toBeInTheDocument();
    await user.click(within(dialog).getByRole('button', { name: 'Join as admin' }));
    await waitFor(() => expect(app.location().pathname).toBe('/admin/organizations/acme'));
    expect(api.find('POST', '/api/v1/organizations/acme:join')).toHaveLength(1);
  });

  it('shows anyone else only their own, without asking for every one', async () => {
    const { api } = await openList(
      { organizations: [acme({ roles: ['member'] }), { id: 'o2', slug: 'other', name: 'Other' }] },
      'member',
    );
    expect(api.find('GET', '/api/v1/organizations').at(-1)!.query.get('all')).toBeNull();
    expect(
      within(screen.getByRole('table')).getByRole('link', { name: 'Acme' }),
    ).toBeInTheDocument();
    expect(screen.queryByText('Other')).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'New organization' })).not.toBeInTheDocument();
  });

  it('creates one with the creator as its admin and opens it', async () => {
    const { api, app } = await openList({ organizations: [] });
    const user = userEvent.setup();
    await user.click(screen.getByRole('button', { name: 'New organization' }));
    const dialog = await screen.findByRole('dialog');
    await user.type(within(dialog).getByLabelText('Name'), 'Globex Corp');
    expect(within(dialog).getByLabelText(/^Slug/)).toHaveValue('globex-corp');
    await user.click(within(dialog).getByRole('button', { name: 'Create organization' }));
    await waitFor(() => expect(app.location().pathname).toBe('/admin/organizations/globex-corp'));
    expect(api.find('POST', '/api/v1/organizations')[0]!.body).toEqual({
      name: 'Globex Corp',
      slug: 'globex-corp',
      firstAdmin: { type: 'self' },
    });
  });

  it('invites a new admin by email and shows the link once', async () => {
    const { api, app } = await openList({ organizations: [] });
    const user = userEvent.setup();
    await user.click(screen.getByRole('button', { name: 'New organization' }));
    const dialog = await screen.findByRole('dialog');
    await user.type(within(dialog).getByLabelText('Name'), 'Initech');
    await user.click(within(dialog).getByRole('radio', { name: /A new person, by invitation/ }));
    await user.type(within(dialog).getByLabelText('Email address'), 'peter@initech.example');
    await user.click(within(dialog).getByRole('button', { name: 'Create organization' }));
    expect(await screen.findByText('Invitation link')).toBeInTheDocument();
    expect(screen.getByText('https://hearthkey.example/invite/hki_org')).toBeInTheDocument();
    expect(api.find('POST', '/api/v1/organizations')[0]!.body).toMatchObject({
      firstAdmin: { type: 'email', email: 'peter@initech.example' },
      sendMail: true,
    });
    await user.click(screen.getByRole('button', { name: 'Done' }));
    await waitFor(() => expect(app.location().pathname).toBe('/admin/organizations/initech'));
  });

  it('turns creating off once the licence lapses, says why, and shows the banner', async () => {
    await openList({ license: { ...communityLicense(), state: 'lapsed' } });
    expect(screen.getByRole('button', { name: 'New organization' })).toBeDisabled();
    expect(screen.getByText('Needs an enterprise licence')).toBeInTheDocument();
    expect(screen.getByText('The enterprise licence has lapsed.')).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Open the licence page' })).toHaveAttribute(
      'href',
      '/admin/license',
    );
  });

  it('gives the date a grace period ends', async () => {
    await openList({
      license: { state: 'grace', graceEndsAt: '2026-10-31T09:00:00.000Z' },
    });
    expect(screen.getByText(/The enterprise licence lapses on/)).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'New organization' })).toBeEnabled();
  });
});

async function openOrganization(
  path: string,
  options: FakeOrganizationsOptions = {},
  role: 'admin' | 'member' = 'admin',
) {
  const { api, orgs } = setUp(options, role);
  const app = renderApp(api, path);
  await screen.findByRole('heading', { name: 'Acme', level: 1 });
  return { api, orgs, app };
}

describe("an organization's projects", () => {
  it('lists the projects it owns with the caller’s roles in each', async () => {
    await openOrganization('/admin/organizations/acme');
    expect(screen.getByRole('tab', { name: 'Projects' })).toHaveAttribute('aria-selected', 'true');
    const row = screen.getByRole('link', { name: 'Payments' }).closest('tr')!;
    expect(within(row).getByText('Admin')).toBeInTheDocument();
    expect(screen.queryByText('Homelab')).not.toBeInTheDocument();
  });

  it('makes a new project in it, and opens the project', async () => {
    const { api, app } = await openOrganization('/admin/organizations/acme');
    const user = userEvent.setup();
    await user.click(screen.getByRole('button', { name: 'New project' }));
    const dialog = await screen.findByRole('dialog');
    await user.type(within(dialog).getByLabelText('Name'), 'Billing');
    await user.click(within(dialog).getByRole('button', { name: 'Create project' }));
    await waitFor(() => expect(app.location().pathname).toBe('/secrets'));
    expect(api.find('POST', '/api/v1/projects')[0]!.body).toMatchObject({
      name: 'Billing',
      organizationId: 'org-acme',
    });
  });

  it('brings in a project that belongs to no organization', async () => {
    const { api } = await openOrganization('/admin/organizations/acme');
    const user = userEvent.setup();
    await user.click(screen.getByRole('button', { name: 'Move a project here' }));
    const dialog = await screen.findByRole('dialog');
    await user.click(within(dialog).getByRole('combobox', { name: 'Project' }));
    await user.click(await screen.findByRole('option', { name: 'Homelab' }));
    await user.click(within(dialog).getByRole('button', { name: 'Move here' }));
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    expect(api.find('PATCH', '/api/v1/projects/homelab')[0]!.body).toEqual({
      organizationId: 'org-acme',
    });
    expect(await screen.findByRole('link', { name: 'Homelab' })).toBeInTheDocument();
  });

  it('takes a project out, removing the members it owns first, as the project settings do', async () => {
    const { api } = await openOrganization('/admin/organizations/acme');
    api.access.people.push(
      { id: 'u-owned', name: 'Olive Owned', email: 'olive@acme.test' },
      { id: 'u-ext', name: 'Ezra External', email: 'ezra@example.com' },
    );
    api.access.memberships.push(
      { id: 'mb-owned', type: 'user', subjectId: 'u-owned', roles: [{ role: 'member' }] },
      {
        id: 'mb-ext',
        type: 'user',
        subjectId: 'u-ext',
        roles: [{ role: 'admin' }],
        external: true,
      },
    );
    const undo = api.fails('PATCH', '/api/v1/projects/payments', 400, 'principal_out_of_scope', {
      users: 1,
      identities: 0,
      groups: 0,
    });
    const user = userEvent.setup();
    const row = screen.getByRole('link', { name: 'Payments' }).closest('tr')!;
    await user.click(within(row).getByRole('button', { name: 'Remove' }));
    const dialog = await screen.findByRole('alertdialog');
    expect(dialog).toHaveAccessibleName('Move Payments out of Acme?');
    const removed = await within(dialog).findByRole('list', {
      name: 'Members that moving removes',
    });
    expect(
      within(removed)
        .getAllByRole('listitem')
        .map((li) => li.textContent),
    ).toEqual([expect.stringContaining('Olive Owned')]);
    // A refusal is shown in place, with what is in the way.
    await user.click(within(dialog).getByRole('button', { name: 'Remove 1 member and move' }));
    expect(await within(dialog).findByText(/1 people/)).toBeInTheDocument();
    undo();
    await user.click(within(dialog).getByRole('button', { name: /move/i }));
    await screen.findByText('This organization owns no projects yet.');
    expect(api.find('DELETE', '/api/v1/projects/payments/memberships/mb-owned')).toHaveLength(1);
    expect(api.find('DELETE', '/api/v1/projects/payments/memberships/mb-ext')).toHaveLength(0);
    expect(api.find('PATCH', '/api/v1/projects/payments').at(-1)!.body).toEqual({
      organizationId: null,
    });
  });

  it("names the members holding the organization's own roles, and waits until they change", async () => {
    const { api } = await openOrganization('/admin/organizations/acme');
    api.access.roles.push({
      slug: 'deployer',
      name: 'Deployer',
      permissions: [],
      organization: { id: 'org-acme', slug: 'acme', name: 'Acme' },
      project: 'payments',
    });
    api.access.people.push({ id: 'u-ext', name: 'Ezra External', email: 'ezra@example.com' });
    api.access.memberships.push({
      id: 'mb-ext',
      type: 'user',
      subjectId: 'u-ext',
      roles: [{ role: 'deployer' }],
      external: true,
    });
    const user = userEvent.setup();
    const row = screen.getByRole('link', { name: 'Payments' }).closest('tr')!;
    await user.click(within(row).getByRole('button', { name: 'Remove' }));
    const dialog = await screen.findByRole('alertdialog');
    const holders = await within(dialog).findByRole('list', {
      name: "Members holding the organization's roles",
    });
    expect(holders).toHaveTextContent('Ezra External');
    expect(within(dialog).getByRole('button', { name: 'Move' })).toBeDisabled();
  });

  it('keeps taking projects out once the licence lapses, but not bringing them in', async () => {
    await openOrganization('/admin/organizations/acme', {
      license: { ...communityLicense(), state: 'lapsed' },
    });
    expect(screen.getByRole('button', { name: 'New project' })).toBeDisabled();
    expect(screen.getByRole('button', { name: 'Move a project here' })).toBeDisabled();
    expect(screen.getByRole('button', { name: 'Remove' })).toBeEnabled();
    expect(screen.getByText('The enterprise licence has lapsed.')).toBeInTheDocument();
  });

  it("shows the licence's banner to its admins, not to its members", async () => {
    await openOrganization(
      '/admin/organizations/acme',
      {
        organizations: [acme({ roles: ['member'] })],
        license: { ...communityLicense(), state: 'lapsed' },
      },
      'member',
    );
    expect(screen.queryByText('The enterprise licence has lapsed.')).not.toBeInTheDocument();
  });

  it('answers a stranger as if it did not exist', async () => {
    const { api } = setUp({ organizations: [acme({ roles: [] })] }, 'member');
    renderApp(api, '/admin/organizations/acme');
    expect(
      await screen.findByText('That organization does not exist, or you are not in it.'),
    ).toBeInTheDocument();
  });
});

describe("an organization's tabs", () => {
  it('shows an admin every tab but the audit log, which is reserved', async () => {
    await openOrganization('/admin/organizations/acme');
    const tabs = screen.getAllByRole('tab').map((tab) => tab.textContent);
    expect(tabs).toEqual([
      'Projects',
      'People',
      'Identities',
      'Groups',
      'Access',
      'Roles',
      'Policy',
      'Settings',
    ]);
  });

  it('shows the audit tab, reserved, to whoever may read the audit log', async () => {
    const user = userEvent.setup();
    await openOrganization('/admin/organizations/acme', {
      organizations: [
        acme({
          permissions: [
            { subject: 'organization', action: ['read'] },
            { subject: 'audit-logs', action: ['read'] },
          ],
        }),
      ],
    });
    await user.click(screen.getByRole('tab', { name: 'Audit' }));
    expect(await screen.findByText(/arrives in a later release/)).toBeInTheDocument();
  });

  it('shows an instance admin who has not joined what they manage, and a way to join for the rest', async () => {
    await openOrganization('/admin/organizations/acme', {
      organizations: [acme({ roles: [] })],
    });
    expect(screen.getAllByRole('tab').map((tab) => tab.textContent)).toEqual([
      'Projects',
      'People',
      'Identities',
      'Groups',
      'Access',
      'Roles',
      'Policy',
      'Settings',
    ]);
    expect(screen.getByRole('button', { name: 'Join as admin' })).toBeInTheDocument();
  });
});

describe("an organization's settings", () => {
  it('renames it and follows a new slug', async () => {
    const { api, app } = await openOrganization('/admin/organizations/acme?tab=settings');
    const user = userEvent.setup();
    const slug = screen.getByLabelText(/^Slug/);
    await user.clear(slug);
    await user.type(slug, 'acme-corp');
    await user.click(screen.getByRole('button', { name: 'Save' }));
    await waitFor(() => expect(app.location().pathname).toBe('/admin/organizations/acme-corp'));
    expect(api.find('PATCH', '/api/v1/organizations/acme')[0]!.body).toEqual({ slug: 'acme-corp' });
  });

  it('refuses to delete it while it owns anything, saying what', async () => {
    const { api } = await openOrganization('/admin/organizations/acme?tab=settings');
    const user = userEvent.setup();
    await user.click(screen.getByRole('button', { name: 'Delete organization' }));
    const dialog = await screen.findByRole('alertdialog');
    await user.type(within(dialog).getByRole('textbox'), 'acme');
    await user.click(within(dialog).getByRole('button', { name: 'Delete organization' }));
    expect(await within(dialog).findByText(/projects 1, people 0/)).toBeInTheDocument();
    expect(api.find('DELETE', '/api/v1/organizations/acme')[0]!.query.get('confirm')).toBe('acme');
  });

  it('deletes an empty one and returns to the list', async () => {
    const { app } = await openOrganization('/admin/organizations/acme?tab=settings', {
      organizations: [acme({ projects: [] })],
    });
    const user = userEvent.setup();
    await user.click(screen.getByRole('button', { name: 'Delete organization' }));
    const dialog = await screen.findByRole('alertdialog');
    await user.type(within(dialog).getByRole('textbox'), 'acme');
    await user.click(within(dialog).getByRole('button', { name: 'Delete organization' }));
    await waitFor(() => expect(app.location().pathname).toBe('/admin/organizations'));
  });

  it('offers no way to leave the organization that owns the caller', async () => {
    await openOrganization('/admin/organizations/acme?tab=settings', {
      organizations: [acme({ owner: true })],
    });
    expect(screen.queryByRole('button', { name: 'Leave organization' })).not.toBeInTheDocument();
  });

  it('is not a tab for a member', async () => {
    await openOrganization(
      '/admin/organizations/acme',
      {
        organizations: [acme({ roles: ['member'] })],
      },
      'member',
    );
    expect(screen.getByRole('tab', { name: 'Projects' })).toBeInTheDocument();
    expect(screen.queryByRole('tab', { name: 'Settings' })).not.toBeInTheDocument();
  });
});

describe('the organization pages under the pseudolocale', () => {
  beforeAll(() => overwriteGetLocale(() => 'en-XA'));
  afterAll(() => overwriteGetLocale(() => 'en'));

  it('renders the list, in grace, from the catalogue', async () => {
    const { api } = setUp({
      license: { state: 'grace', graceEndsAt: '2026-10-31T09:00:00.000Z' },
      organizations: [acme(), { id: 'o2', slug: 'old', name: 'Old', deleted: true }],
    });
    renderApp(api, '/admin/organizations');
    await screen.findByRole('heading', { name: /^\[/, level: 1 });
    expectNoEnglish();
  });

  it("renders an organization's projects from the catalogue", async () => {
    const { api } = setUp({ organizations: [acme({ roles: [] })] });
    renderApp(api, '/admin/organizations/acme');
    await screen.findByRole('heading', { name: 'Acme', level: 1 });
    await screen.findByRole('link', { name: 'Payments' });
    expectNoEnglish();
  });

  it("renders an organization's settings from the catalogue", async () => {
    const { api } = setUp();
    renderApp(api, '/admin/organizations/acme?tab=settings');
    await screen.findByRole('heading', { name: 'Acme', level: 1 });
    await screen.findAllByRole('heading', { name: /^\[/, level: 2 });
    expectNoEnglish();
  });
});
