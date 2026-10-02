// @vitest-environment jsdom
import { afterEach, describe, expect, it } from 'vitest';
import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { overwriteGetLocale } from '@/paraglide/runtime';
import {
  addressParams,
  currentAddress,
  expectBadCursorDropped,
  expectPagingByAddress,
  expectSearchReplaces,
  fromNow,
  fakeApi,
  historyGo,
  pagesControl,
  renderApp,
  renderAppInBrowser,
} from '@/test/harness';
import type { FakeApi } from '@/test/harness';
import type { Rule } from '@/lib/api';

const accessPath = '/access?project=homelab';
const membershipsPath = '/api/v1/projects/homelab/memberships';

/** An example document, as the Jellyfin operator role holds it. */
const operatorRules: Rule[] = [
  {
    subject: 'secrets',
    action: ['describeSecret', 'readValue'],
    conditions: { environment: { $in: ['dev', 'staging'] }, secretPath: { $glob: '/jellyfin/**' } },
  },
  {
    subject: 'secrets',
    action: ['describeSecret', 'readValue', 'create', 'edit'],
    conditions: { environment: 'dev' },
  },
  {
    subject: 'secrets',
    inverted: true,
    action: ['readValue'],
    conditions: { secretName: { $glob: '*_ROOT_*' } },
  },
  { subject: 'secret-folders', action: ['read', 'create'] },
];

/**
 * The project: an admin, a temporary developer, someone who holds a
 * role through a group, a disabled person and an expired grant.
 */
function seeded() {
  const api = fakeApi({ signedIn: true });
  api.identities.push({
    id: 'id-1',
    name: 'terraform-runner',
    clientId: 'client-1',
    lastLoginAt: null,
  });
  api.identities.push({ id: 'id-2', name: 'ci-deploy', clientId: 'client-2', lastLoginAt: null });
  api.access.people.push(
    { id: 'u1', name: 'Erik Steinke', email: 'erik@example.com' },
    { id: 'u2', name: 'Dana Okafor', email: 'dana@example.com' },
    { id: 'u3', name: 'Sam Whitfield', email: 'sam@example.com' },
    { id: 'u4', name: 'Lee Marchetti', email: 'lee@example.com', status: 'disabled' },
    { id: 'u5', name: 'Priya Raman', email: 'priya@example.com' },
  );
  api.access.groups.push({ id: 'g1', slug: 'platform', name: 'Platform', memberCount: 5 });
  api.access.roles.push({
    slug: 'jellyfin-operator',
    name: 'Jellyfin operator',
    permissions: operatorRules,
  });
  api.access.memberships.push(
    { id: 'mb-1', type: 'user', subjectId: 'u1', roles: [{ role: 'admin' }] },
    {
      id: 'mb-2',
      type: 'user',
      subjectId: 'u2',
      roles: [{ role: 'member', temporaryRange: '4h', endsAt: fromNow(192) }],
    },
    {
      id: 'mb-3',
      type: 'user',
      subjectId: 'u3',
      roles: [{ role: 'jellyfin-operator' }],
      viaGroups: [{ slug: 'platform', roles: ['viewer'] }],
      privileges: [
        {
          slug: 'shared-tz',
          permissions: [
            {
              subject: 'secrets',
              action: ['describeSecret', 'readValue'],
              conditions: { secretPath: '/shared', secretName: 'TZ' },
            },
          ],
        },
      ],
    },
    { id: 'mb-4', type: 'user', subjectId: 'u4', roles: [{ role: 'member' }] },
    {
      id: 'mb-5',
      type: 'user',
      subjectId: 'u5',
      roles: [{ role: 'member', temporaryRange: '7d', endsAt: fromNow(-4320) }],
    },
    { id: 'mb-6', type: 'identity', subjectId: 'id-1', roles: [{ role: 'viewer' }] },
    { id: 'mb-7', type: 'group', subjectId: 'g1', roles: [{ role: 'viewer' }] },
  );
  return api;
}

async function openPage(api: FakeApi) {
  const app = renderApp(api, accessPath);
  await screen.findByText('Sam Whitfield');
  return app;
}

/** The row a person's name sits in. */
function rowFor(name: string) {
  const cell = screen.getByText(name).closest('tr');
  if (!cell) throw new Error(`no row for ${name}`);
  return cell;
}

async function openRowMenu(user: ReturnType<typeof userEvent.setup>, name: string) {
  await user.click(within(rowFor(name)).getByRole('button', { name: `Actions for ${name}` }));
  return screen.findByRole('menu');
}

/** Types into a dialog's role picker and chooses the role it offers. */
async function pickRole(
  user: ReturnType<typeof userEvent.setup>,
  dialog: HTMLElement,
  name: string,
) {
  await user.type(within(dialog).getByRole('combobox', { name: 'Roles' }), name);
  await user.click(await screen.findByRole('option', { name }));
}

// The rows-per-page choice is stored for the browser; no test inherits one.
afterEach(() => localStorage.clear());

describe('project access', () => {
  it('lists the members of each kind with counts on the tabs', async () => {
    await openPage(seeded());
    expect(screen.getByRole('tab', { name: /Users/ })).toHaveTextContent('5');
    expect(screen.getByRole('tab', { name: /Identities/ })).toHaveTextContent('1');
    expect(screen.getByRole('tab', { name: /Groups/ })).toHaveTextContent('1');
    expect(screen.getByText('Erik Steinke')).toBeInTheDocument();
  });

  it('asks for one page per readable kind, and not the directory', async () => {
    const api = seeded();
    await openPage(api);
    const reads = api.find('GET', membershipsPath).map((c) => c.query.toString());
    // Each tab's first page at the stored size, unfiltered, whose total is
    // the tab's count; and the admins of the two kinds that can be one, every
    // page of them, for the last-admin check.
    expect(reads.filter((q) => !q.includes('role='))).toEqual([
      'type=user&limit=50',
      'type=identity&limit=50',
      'type=group&limit=50',
    ]);
    expect(reads.filter((q) => q.includes('role='))).toEqual([
      'type=user&role=admin&limit=1000',
      'type=group&role=admin&limit=1000',
    ]);
    expect(api.find('GET', '/api/v1/directory/users')).toHaveLength(0);
  });

  it('shows each user’s email in a column of its own', async () => {
    await openPage(seeded());
    expect(screen.getByRole('columnheader', { name: 'Email' })).toBeInTheDocument();
    expect(within(rowFor('Erik Steinke')).getByText('erik@example.com')).toBeInTheDocument();
    expect(within(rowFor('Lee Marchetti')).getByText('lee@example.com')).toBeInTheDocument();
  });

  it('marks a temporary grant, an expired one and a disabled person', async () => {
    await openPage(seeded());
    expect(within(rowFor('Dana Okafor')).getByText(/left/)).toBeInTheDocument();
    expect(within(rowFor('Priya Raman')).getByText(/^Expired/)).toBeInTheDocument();
    expect(within(rowFor('Lee Marchetti')).getByText('Disabled')).toBeInTheDocument();
    // An expired row offers the one thing left to do with it.
    expect(
      within(rowFor('Priya Raman')).getByRole('button', { name: 'Remove' }),
    ).toBeInTheDocument();
  });

  it('says how access is held, and counts the privileges', async () => {
    await openPage(seeded());
    const sam = within(rowFor('Sam Whitfield'));
    expect(sam.getByText(/Group/)).toBeInTheDocument();
    expect(sam.getByText('Direct')).toBeInTheDocument();
    expect(sam.getByText('1')).toBeInTheDocument();
    expect(within(rowFor('Erik Steinke')).getByText('Direct')).toBeInTheDocument();
  });

  it('shows the other kinds on their own tabs', async () => {
    const api = seeded();
    await openPage(api);
    const user = userEvent.setup();
    await user.click(screen.getByRole('tab', { name: /Identities/ }));
    expect(await screen.findByText('terraform-runner')).toBeInTheDocument();
    await user.click(screen.getByRole('tab', { name: /Groups/ }));
    expect(await screen.findByText('Platform')).toBeInTheDocument();
    expect(screen.getByText('5 members')).toBeInTheDocument();
  });

  it("refuses to take away the last admin's membership or their Admin role", async () => {
    const api = seeded();
    await openPage(api);
    const user = userEvent.setup();
    const menu = await openRowMenu(user, 'Erik Steinke');
    const remove = within(menu).getByRole('menuitem', { name: 'Remove' });
    expect(remove).toHaveAttribute('data-disabled');
    expect(within(menu).getByText(/keeps at least one administrator/)).toBeInTheDocument();

    await user.click(within(menu).getByRole('menuitem', { name: 'Change roles' }));
    const dialog = await screen.findByRole('dialog');
    // Admin stays chosen: its chip has no remove button, Backspace leaves it
    // and its option cannot be turned off.
    expect(within(dialog).getByText('Admin')).toBeInTheDocument();
    expect(within(dialog).queryByRole('button', { name: 'Remove Admin' })).toBeNull();
    const roles = within(dialog).getByRole('combobox', { name: 'Roles' });
    await user.click(roles);
    await user.keyboard('{Backspace}');
    expect(within(dialog).getByText('Admin')).toBeInTheDocument();
    expect(await screen.findByRole('option', { name: 'Admin' })).toHaveAttribute(
      'aria-disabled',
      'true',
    );
    expect(within(dialog).getByText(/keeps at least one administrator/)).toBeInTheDocument();
    expect(api.find('DELETE', `${membershipsPath}/mb-1`)).toHaveLength(0);
  });

  it('counts admins across every page, not the one on screen', async () => {
    const api = seeded();
    // Fifteen more people, the last of them a second admin, on the second page of ten.
    for (let i = 0; i < 15; i++) {
      api.access.people.push({ id: `u-x${i}`, name: `Extra ${i}`, email: `x${i}@example.com` });
      api.access.memberships.push({
        id: `mb-x${i}`,
        type: 'user',
        subjectId: `u-x${i}`,
        roles: [{ role: i === 14 ? 'admin' : 'viewer' }],
      });
    }
    localStorage.setItem('hearthkey.pageSize', '10');
    await openPage(api);
    const user = userEvent.setup();
    expect(screen.queryByText('Extra 14')).not.toBeInTheDocument();
    // Erik is not the last admin, though he is the only one on this page.
    const menu = await openRowMenu(user, 'Erik Steinke');
    expect(within(menu).getByRole('menuitem', { name: 'Remove' })).not.toHaveAttribute(
      'data-disabled',
    );
    const admins = api.find('GET', membershipsPath).filter((c) => c.query.get('role') === 'admin');
    expect(admins.map((c) => c.query.get('type'))).toEqual(['user', 'group']);
  });

  it('pages a tab, and starts again at the first page when its filter changes', async () => {
    const api = seeded();
    for (let i = 0; i < 12; i++) {
      api.access.people.push({ id: `u-x${i}`, name: `Extra ${i}`, email: `x${i}@example.com` });
      api.access.memberships.push({
        id: `mb-x${i}`,
        type: 'user',
        subjectId: `u-x${i}`,
        roles: [{ role: 'viewer' }],
      });
    }
    localStorage.setItem('hearthkey.pageSize', '10');
    await openPage(api);
    const user = userEvent.setup();
    const pages = screen.getByRole('navigation', { name: 'Pages' });
    expect(pages).toHaveTextContent('1–10 of 17');
    // The tab's count is every member, not the page.
    expect(screen.getByRole('tab', { name: /Users/ })).toHaveTextContent('17');
    await user.click(within(pages).getByRole('button', { name: 'Next page' }));
    await waitFor(() => expect(pages).toHaveTextContent('11–17 of 17'));
    const second = api.find('GET', membershipsPath).at(-1)!;
    expect(second.query.get('type')).toBe('user');
    expect(second.query.get('cursor')).toBeTruthy();

    await user.click(screen.getByRole('button', { name: 'All roles' }));
    await user.click(
      within(await screen.findByRole('menu')).getByRole('menuitemradio', { name: 'Viewer' }),
    );
    // Sam holds Viewer through a group, and the twelve directly.
    await waitFor(() => expect(pages).toHaveTextContent('1–10 of 13'));
    const filtered = api.find('GET', membershipsPath).at(-1)!;
    expect(filtered.query.get('role')).toBe('viewer');
    expect(filtered.query.has('cursor')).toBe(false);
  });

  it('changes the roles of a membership, keeping its temporary grant', async () => {
    const api = seeded();
    await openPage(api);
    const user = userEvent.setup();
    const menu = await openRowMenu(user, 'Dana Okafor');
    await user.click(within(menu).getByRole('menuitem', { name: 'Change roles' }));
    const dialog = await screen.findByRole('dialog');
    await pickRole(user, dialog, 'Viewer');
    await user.click(within(dialog).getByRole('button', { name: 'Save' }));

    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    const [patch] = api.find('PATCH', `${membershipsPath}/mb-2`);
    expect(patch.body).toEqual({
      roles: [{ role: 'viewer' }, { role: 'member', temporaryRange: '4h' }],
    });
  });

  it('grants a role for a while, leaving what is held alone', async () => {
    const api = seeded();
    await openPage(api);
    const user = userEvent.setup();
    const menu = await openRowMenu(user, 'Lee Marchetti');
    await user.click(within(menu).getByRole('menuitem', { name: 'Grant temporarily' }));
    const dialog = await screen.findByRole('dialog');
    await user.click(within(dialog).getByRole('button', { name: 'Grant' }));

    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    const [patch] = api.find('PATCH', `${membershipsPath}/mb-4`);
    expect(patch.body).toEqual({
      roles: [{ role: 'member' }, { role: 'admin', temporaryRange: '4h' }],
    });
  });

  it('adds someone found in the directory, with their email', async () => {
    const api = seeded();
    api.access.people.push({ id: 'u6', name: 'Noor Haddad', email: 'noor@example.com' });
    await openPage(api);
    const user = userEvent.setup();
    await user.click(screen.getByRole('button', { name: 'Add user' }));
    const dialog = await screen.findByRole('dialog');
    const search = within(dialog).getByRole('combobox', { name: /Search the directory/ });
    await user.type(search, 'noor');
    await user.click(await screen.findByRole('option', { name: /Noor Haddad/ }));
    expect(search).toHaveValue('Noor Haddad');
    expect(within(dialog).getByText('noor@example.com')).toBeInTheDocument();
    await pickRole(user, dialog, 'Developer');
    await user.click(within(dialog).getByRole('button', { name: 'Add to project' }));

    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    const [post] = api.find('POST', membershipsPath);
    expect(post.body).toEqual({
      subject: { type: 'user', id: 'u6' },
      roles: [{ role: 'member' }],
    });
    expect(await screen.findByText('Noor Haddad')).toBeInTheDocument();
  });

  it('adds an identity from its own tab, offering only identities', async () => {
    const api = seeded();
    await openPage(api);
    const user = userEvent.setup();
    await user.click(screen.getByRole('tab', { name: /Identities/ }));
    await user.click(await screen.findByRole('button', { name: 'Add identity' }));
    const dialog = await screen.findByRole('dialog');
    expect(within(dialog).queryByLabelText(/Search the directory/)).not.toBeInTheDocument();
    // terraform-runner is already a member, so only ci-deploy is offered.
    await user.click(within(dialog).getByRole('combobox', { name: /Identity/ }));
    expect(await screen.findByRole('option', { name: 'ci-deploy' })).toBeInTheDocument();
    expect(screen.queryByRole('option', { name: /terraform-runner/ })).toBeNull();
    await user.click(screen.getByRole('option', { name: 'ci-deploy' }));
    await pickRole(user, dialog, 'Viewer');
    await user.click(within(dialog).getByRole('button', { name: 'Add to project' }));

    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    const [post] = api.find('POST', membershipsPath);
    expect(post.body).toEqual({
      subject: { type: 'identity', id: 'id-2' },
      roles: [{ role: 'viewer' }],
    });
    expect(await screen.findByText('ci-deploy')).toBeInTheDocument();
  });

  it('makes a new identity from the add dialog, adds it, then shows its secret once', async () => {
    const api = seeded();
    await openPage(api);
    const user = userEvent.setup();
    await user.click(screen.getByRole('tab', { name: /Identities/ }));
    await user.click(await screen.findByRole('button', { name: 'Add identity' }));
    const dialog = await screen.findByRole('dialog');
    await user.type(within(dialog).getByRole('combobox', { name: /Identity/ }), 'backup-bot');
    await user.click(await screen.findByRole('option', { name: /Create backup-bot/ }));
    expect(within(dialog).getByText(/client secret is shown once/)).toBeInTheDocument();
    await pickRole(user, dialog, 'Viewer');
    await user.click(within(dialog).getByRole('button', { name: 'Add to project' }));

    const secret = await screen.findByRole('dialog', { name: /backup-bot is ready/ });
    const [created] = api.find('POST', '/api/v1/identities');
    expect(created.body).toEqual({ name: 'backup-bot' });
    const made = api.identities.find((identity) => identity.name === 'backup-bot');
    const [post] = api.find('POST', membershipsPath);
    expect(post.body).toEqual({
      subject: { type: 'identity', id: made?.id },
      roles: [{ role: 'viewer' }],
    });
    expect(within(secret).getAllByText(new RegExp(`secret-${made?.id}`)).length).toBeGreaterThan(0);
    // Only its own button closes it.
    await user.keyboard('{Escape}');
    expect(screen.getByRole('dialog', { name: /backup-bot is ready/ })).toBeInTheDocument();
    await user.click(within(secret).getByRole('button', { name: 'I have saved it' }));

    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    expect(await screen.findByText('backup-bot')).toBeInTheDocument();
  });

  it('offers no new identity to someone who may not create one', async () => {
    const api = seeded();
    api.session!.instanceRole = 'member';
    api.session!.canCreateIdentities = false;
    await openPage(api);
    const user = userEvent.setup();
    await user.click(screen.getByRole('tab', { name: /Identities/ }));
    await user.click(await screen.findByRole('button', { name: 'Add identity' }));
    const dialog = await screen.findByRole('dialog');
    await user.type(within(dialog).getByRole('combobox', { name: /Identity/ }), 'backup-bot');
    await waitFor(() => expect(screen.queryByRole('option', { name: /Create/ })).toBeNull());
  });

  it("offers no new identity in an instance-level project when only an organization's grant allows one", async () => {
    const api = seeded();
    api.session!.instanceRole = 'member';
    // `/auth/me` says yes because of the organization; the instance says no.
    api.session!.canCreateIdentities = true;
    api.session!.instanceCanCreateIdentities = false;
    await openPage(api);
    const user = userEvent.setup();
    await user.click(screen.getByRole('tab', { name: /Identities/ }));
    await user.click(await screen.findByRole('button', { name: 'Add identity' }));
    const dialog = await screen.findByRole('dialog');
    await user.type(within(dialog).getByRole('combobox', { name: /Identity/ }), 'backup-bot');
    await waitFor(() => expect(screen.queryByRole('option', { name: /Create/ })).toBeNull());
  });

  it("makes a new identity in the project's organization, when it lets the caller", async () => {
    const api = seeded();
    const acme = { id: 'o1', slug: 'acme', name: 'Acme' };
    api.projects[0].organization = acme;
    api.session!.organizations = [
      {
        ...acme,
        roles: ['member'],
        viaGroups: [],
        owner: false,
        canCreateProjects: false,
        canCreateIdentities: true,
      },
    ];
    await openPage(api);
    const user = userEvent.setup();
    await user.click(screen.getByRole('tab', { name: /Identities/ }));
    await user.click(await screen.findByRole('button', { name: 'Add identity' }));
    const dialog = await screen.findByRole('dialog');
    await user.type(within(dialog).getByRole('combobox', { name: /Identity/ }), 'backup-bot');
    await user.click(await screen.findByRole('option', { name: /Create backup-bot/ }));
    await pickRole(user, dialog, 'Viewer');
    await user.click(within(dialog).getByRole('button', { name: 'Add to project' }));
    await screen.findByRole('dialog', { name: /backup-bot is ready/ });
    expect(api.find('POST', '/api/v1/identities')[0].body).toEqual({
      name: 'backup-bot',
      organizationId: 'o1',
    });
  });

  it('adds the identity it made on a retry rather than making another', async () => {
    const api = seeded();
    await openPage(api);
    const user = userEvent.setup();
    await user.click(screen.getByRole('tab', { name: /Identities/ }));
    await user.click(await screen.findByRole('button', { name: 'Add identity' }));
    const dialog = await screen.findByRole('dialog');
    await user.type(within(dialog).getByRole('combobox', { name: /Identity/ }), 'backup-bot');
    await user.click(await screen.findByRole('option', { name: /Create backup-bot/ }));
    await pickRole(user, dialog, 'Viewer');
    const undo = api.fails('POST', membershipsPath);
    await user.click(within(dialog).getByRole('button', { name: 'Add to project' }));
    await waitFor(() => expect(api.find('POST', '/api/v1/identities')).toHaveLength(1));
    // Still the add dialog, with the refusal, and no secret over it yet.
    expect(await within(dialog).findByRole('alert')).toBeInTheDocument();
    expect(screen.queryByRole('dialog', { name: /is ready/ })).toBeNull();

    undo();
    await user.click(within(dialog).getByRole('button', { name: 'Add to project' }));
    expect(await screen.findByRole('dialog', { name: /backup-bot is ready/ })).toBeInTheDocument();
    expect(api.find('POST', '/api/v1/identities')).toHaveLength(1);
    const made = api.identities.find((identity) => identity.name === 'backup-bot');
    expect(api.find('POST', membershipsPath).at(-1)?.body).toMatchObject({
      subject: { type: 'identity', id: made?.id },
    });
  });

  it('adds a group found by typing its name', async () => {
    const api = seeded();
    api.access.groups.push({ id: 'g2', slug: 'media', name: 'Media', memberCount: 2 });
    api.access.groups.push({ id: 'g3', slug: 'backups', name: 'Backups', memberCount: 1 });
    await openPage(api);
    const user = userEvent.setup();
    await user.click(screen.getByRole('tab', { name: /Groups/ }));
    await user.click(await screen.findByRole('button', { name: 'Add group' }));
    const dialog = await screen.findByRole('dialog');
    await user.type(within(dialog).getByRole('combobox', { name: 'Group' }), 'med');
    expect(screen.queryByRole('option', { name: /Backups/ })).toBeNull();
    await user.click(await screen.findByRole('option', { name: /Media/ }));
    await pickRole(user, dialog, 'Viewer');
    await user.click(within(dialog).getByRole('button', { name: 'Add to project' }));

    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    const [post] = api.find('POST', membershipsPath);
    expect(post.body).toEqual({
      subject: { type: 'group', id: 'g2' },
      roles: [{ role: 'viewer' }],
    });
  });

  it('narrows a tab by its search field and its role filter', async () => {
    const api = seeded();
    await openPage(api);
    const user = userEvent.setup();
    await user.type(screen.getByRole('searchbox', { name: 'Search users' }), 'dana');
    await waitFor(() => expect(screen.queryByText('Erik Steinke')).not.toBeInTheDocument());
    expect(screen.getByText('Dana Okafor')).toBeInTheDocument();
    await user.type(screen.getByRole('searchbox', { name: 'Search users' }), 'x');
    expect(await screen.findByText('Nothing here matches that.')).toBeInTheDocument();
    await user.clear(screen.getByRole('searchbox', { name: 'Search users' }));

    // A role held through a group counts as held: the server says so.
    await user.click(screen.getByRole('button', { name: 'All roles' }));
    await user.click(
      within(await screen.findByRole('menu')).getByRole('menuitemradio', { name: 'Viewer' }),
    );
    await waitFor(() => expect(screen.queryByText('Erik Steinke')).not.toBeInTheDocument());
    expect(screen.getByText('Sam Whitfield')).toBeInTheDocument();
    expect(screen.queryByText('Dana Okafor')).not.toBeInTheDocument();
    const searched = api.find('GET', membershipsPath).filter((c) => c.query.has('search'));
    expect(searched.at(-1)!.query.get('search')).toBe('danax');
    const last = api.find('GET', membershipsPath).at(-1)!;
    expect(last.query.toString()).toBe('type=user&role=viewer&limit=50');
  });

  it('leaves a hidden role out of the picker and words the refusal', async () => {
    const api = seeded();
    const viewer = api.access.roles.find((r) => r.slug === 'viewer');
    if (viewer) {
      viewer.hidden = true;
      viewer.hiddenBy = 'instance';
    }
    await openPage(api);
    const user = userEvent.setup();
    await user.click(screen.getByRole('button', { name: 'Add user' }));
    const dialog = await screen.findByRole('dialog');
    await user.click(within(dialog).getByRole('combobox', { name: 'Roles' }));
    expect(await screen.findByRole('option', { name: 'Developer' })).toBeInTheDocument();
    expect(screen.queryByRole('option', { name: /Viewer/ })).not.toBeInTheDocument();
    // Escape closes the list, not the dialog.
    await user.keyboard('{Escape}');
    await waitFor(() => expect(screen.queryByRole('listbox')).not.toBeInTheDocument());
    expect(screen.getByRole('dialog')).toBeInTheDocument();

    // A membership that already holds it keeps it, marked, and can take it away.
    await user.click(within(dialog).getByRole('button', { name: 'Cancel' }));
    await user.click(screen.getByRole('tab', { name: /Identities/ }));
    const menu = await openRowMenu(user, 'terraform-runner');
    await user.click(within(menu).getByRole('menuitem', { name: 'Change roles' }));
    const roles = await screen.findByRole('dialog');
    expect(within(roles).getByRole('button', { name: 'Remove Viewer' })).toBeInTheDocument();
    expect(within(roles).getByText(/no longer offered/)).toBeInTheDocument();
  });

  it('renders the example as Denied, naming the forbid rule', async () => {
    const api = seeded();
    await openPage(api);
    const user = userEvent.setup();
    const menu = await openRowMenu(user, 'Sam Whitfield');
    await user.click(within(menu).getByRole('menuitem', { name: 'Effective access' }));
    const sheet = await screen.findByRole('dialog');

    await user.click(within(sheet).getByLabelText('Environment'));
    await user.click(await screen.findByRole('option', { name: 'prod' }));
    await user.type(within(sheet).getByLabelText('Address'), '/jellyfin/DB_ROOT_PASSWORD');
    await user.click(within(sheet).getByRole('button', { name: 'Check' }));

    expect(await within(sheet).findByRole('status')).toHaveTextContent('Denied');
    expect(within(sheet).getByText('forbid wins')).toBeInTheDocument();
    // The allow it came with, and the rule that beat it.
    expect(within(sheet).getByText('Viewer')).toBeInTheDocument();
    expect(within(sheet).getByText(/through group/)).toBeInTheDocument();
    const forbidden = within(sheet).getByText('Jellyfin operator').closest('li');
    expect(forbidden).not.toBeNull();
    expect(within(forbidden as HTMLElement).getByText('Forbid')).toBeInTheDocument();
    expect(within(forbidden as HTMLElement).getByText('rule 3')).toBeInTheDocument();
    expect(within(forbidden as HTMLElement).getByText('*_ROOT_*')).toBeInTheDocument();

    const [check] = api.find('POST', '/api/v1/projects/homelab/permissions:check');
    expect(check.body).toEqual({
      on: 'secrets',
      action: 'readValue',
      environment: 'prod',
      secretPath: '/jellyfin',
      secretName: 'DB_ROOT_PASSWORD',
      subject: { type: 'user', id: 'u3' },
    });
  });

  it('lists a membership’s additional privileges and adds one from a shorthand', async () => {
    const api = seeded();
    await openPage(api);
    const user = userEvent.setup();
    const menu = await openRowMenu(user, 'Sam Whitfield');
    await user.click(within(menu).getByRole('menuitem', { name: 'Additional privileges' }));
    const sheet = await screen.findByRole('dialog');
    expect(
      await within(sheet).findByRole('button', { name: 'Remove shared-tz' }),
    ).toBeInTheDocument();

    await user.type(within(sheet).getByLabelText(/^Name/), 'jellyfin-read');
    await user.type(within(sheet).getByLabelText(/^Path/), '/jellyfin/**');
    await user.click(within(sheet).getByRole('button', { name: 'Add privilege' }));

    const [post] = api.find('POST', `${membershipsPath}/mb-3/privileges`);
    await waitFor(() => expect(post).toBeDefined());
    expect(post.body).toEqual({
      slug: 'jellyfin-read',
      permissions: [
        {
          subject: 'secrets',
          action: ['describeSecret', 'readValue'],
          conditions: { secretPath: { $glob: '/jellyfin/**' } },
        },
      ],
    });
    expect(await within(sheet).findByText('jellyfin-read')).toBeInTheDocument();
  });

  it('removes a membership behind a confirmation', async () => {
    const api = seeded();
    await openPage(api);
    const user = userEvent.setup();
    await user.click(within(rowFor('Priya Raman')).getByRole('button', { name: 'Remove' }));
    const confirm = await screen.findByRole('alertdialog');
    await user.click(within(confirm).getByRole('button', { name: 'Remove' }));
    await waitFor(() => expect(screen.queryByText('Priya Raman')).not.toBeInTheDocument());
    expect(api.find('DELETE', `${membershipsPath}/mb-5`)).toHaveLength(1);
  });

  it('leaves out every control the caller may not use', async () => {
    const api = seeded();
    // A developer: read on the membership subjects, and nothing else.
    api.permissions = [
      { subject: 'secrets', action: ['describeSecret', 'readValue'] },
      { subject: 'member', action: ['read'] },
      { subject: 'role', action: ['read'] },
    ];
    await openPage(api);
    const user = userEvent.setup();
    expect(screen.queryByRole('button', { name: 'Add user' })).not.toBeInTheDocument();
    // Search and filter are reading, so they stay.
    expect(screen.getByRole('searchbox', { name: 'Search users' })).toBeInTheDocument();
    // Identities and groups are not readable, so neither tab nor list appears.
    expect(screen.queryByRole('tab', { name: /Identities/ })).not.toBeInTheDocument();
    expect(api.find('GET', membershipsPath).map((c) => c.query.get('type'))).toEqual([
      'user',
      'user',
    ]);

    const menu = await openRowMenu(user, 'Dana Okafor');
    expect(within(menu).queryByRole('menuitem', { name: 'Change roles' })).not.toBeInTheDocument();
    expect(within(menu).queryByRole('menuitem', { name: 'Remove' })).not.toBeInTheDocument();
    expect(within(menu).getByRole('menuitem', { name: 'Effective access' })).toBeInTheDocument();
  });

  it('shows the default error screen when the page fails to load', async () => {
    const api = seeded();
    api.fails('GET', '/api/v1/projects/homelab/permissions', 403, 'permission_denied');
    renderApp(api, accessPath);

    expect(await screen.findByRole('alert')).toHaveTextContent('You are not allowed to do that.');
    expect(screen.getByRole('button', { name: 'Try again' })).toBeInTheDocument();
  });

  it('pages the roles, and starts again at the first page on a search', async () => {
    const api = fakeApi({ signedIn: true });
    for (let i = 0; i < 25; i++) {
      const n = String(i).padStart(2, '0');
      api.access.roles.push({ slug: `custom-${n}`, name: `Custom ${n}`, permissions: [] });
    }
    localStorage.setItem('hearthkey.pageSize', '25');
    renderApp(api, '/access?project=homelab&tab=roles');
    const user = userEvent.setup();

    const pages = await screen.findByRole('navigation', { name: 'Pages' });
    // The four built-ins and twenty-five custom roles.
    expect(pages).toHaveTextContent('1–25 of 29');
    await user.click(within(pages).getByRole('button', { name: 'Next page' }));
    await waitFor(() => expect(pages).toHaveTextContent('26–29 of 29'));
    expect(screen.getByText('Custom 24')).toBeInTheDocument();

    await user.type(screen.getByPlaceholderText('Search roles'), 'Custom 0');
    await waitFor(() => expect(pages).toHaveTextContent('1–10 of 10'));
    expect(screen.getByText('Custom 00')).toBeInTheDocument();
  });
});

/**
 * A project with `count` members of every kind and `count` custom roles, each
 * named in two halves (Alpha and Beta) and holding viewer or member in turn.
 */
function crowded(count: number) {
  const api = fakeApi({ signedIn: true });
  for (let i = 0; i < count; i++) {
    const n = String(i).padStart(2, '0');
    const half = i % 2 ? 'Beta' : 'Alpha';
    const roles = [{ role: i % 2 ? 'member' : 'viewer' }];
    api.access.people.push({ id: `u-c${n}`, name: `${half} person ${n}`, email: `p${n}@x.io` });
    api.access.memberships.push({ id: `mb-u${n}`, type: 'user', subjectId: `u-c${n}`, roles });
    api.identities.push({
      id: `i-c${n}`,
      name: `${half}-robot-${n}`,
      clientId: n,
      lastLoginAt: null,
    });
    api.access.memberships.push({ id: `mb-i${n}`, type: 'identity', subjectId: `i-c${n}`, roles });
    api.access.groups.push({
      id: `g-c${n}`,
      slug: `team-${n}`,
      name: `${half} team ${n}`,
      memberCount: 1,
    });
    api.access.memberships.push({ id: `mb-g${n}`, type: 'group', subjectId: `g-c${n}`, roles });
    api.access.roles.push({ slug: `custom-${n}`, name: `${half} role ${n}`, permissions: [] });
  }
  return api;
}

const acme = { id: 'o1', slug: 'acme', name: 'Acme' };

/** The seeded project, owned by Acme, which also grants two rows of its own. */
function inAcme() {
  const api = seeded();
  api.projects[0].organization = acme;
  api.access.people.push({ id: 'u6', name: 'Olga Orgwide', email: 'olga@acme.test' });
  api.access.groups.push({ id: 'g2', slug: 'auditors', name: 'Auditors', memberCount: 2 });
  api.access.memberships.push(
    {
      id: 'org-mb-1',
      type: 'user',
      subjectId: 'u6',
      roles: [{ role: 'viewer' }],
      inheritedFrom: acme,
    },
    {
      id: 'org-mb-2',
      type: 'group',
      subjectId: 'g2',
      roles: [{ role: 'viewer' }],
      inheritedFrom: acme,
    },
  );
  const sam = api.access.memberships.find((mb) => mb.id === 'mb-3')!;
  sam.viaGroups = [{ slug: 'platform', roles: ['viewer'], organization: acme }];
  return api;
}

describe('project access, inherited from the organization', () => {
  it("lists the organization's rows after the project's own, under a heading, marked", async () => {
    await openPage(inAcme());
    const rows = screen.getAllByRole('row').map((row) => row.textContent ?? '');
    const heading = rows.findIndex((text) => text.startsWith('From Acme'));
    expect(heading).toBeGreaterThan(rows.findIndex((text) => text.includes('Priya Raman')));
    expect(rows[heading + 1]).toContain('Olga Orgwide');
    expect(within(rowFor('Olga Orgwide')).getByText('Inherited')).toBeInTheDocument();
    expect(within(rowFor('Erik Steinke')).queryByText('Inherited')).not.toBeInTheDocument();
    // VIA names the organization, and the group a member's access comes through there.
    expect(within(rowFor('Olga Orgwide')).getByText(/^Organization/)).toHaveTextContent(
      'Organization acme',
    );
    expect(within(rowFor('Sam Whitfield')).getByText(/group/)).toHaveTextContent(
      'Organization acme, group platform',
    );
  });

  it('offers nothing but effective access on an inherited row', async () => {
    const api = inAcme();
    await openPage(api);
    const user = userEvent.setup();
    const menu = await openRowMenu(user, 'Olga Orgwide');
    expect(
      within(menu)
        .getAllByRole('menuitem')
        .map((item) => item.textContent),
    ).toEqual(['Effective access']);
    await user.keyboard('{Escape}');

    await user.click(screen.getByRole('tab', { name: /Groups/ }));
    await screen.findByText('Auditors');
    expect(screen.getAllByRole('row').some((row) => row.textContent?.startsWith('From Acme'))).toBe(
      true,
    );
    const groupMenu = await openRowMenu(user, 'Auditors');
    expect(within(groupMenu).queryByRole('menuitem', { name: 'Remove' })).not.toBeInTheDocument();
  });

  it('names the organization, its group and its guardrails in a checked answer', async () => {
    const api = inAcme();
    api.access.guardrails = [
      {
        organization: 'acme',
        slug: 'prod-human-only',
        permissions: [
          {
            subject: 'secrets',
            inverted: true,
            action: ['readValue'],
            conditions: { environment: 'prod' },
          },
        ],
      },
    ];
    await openPage(api);
    const user = userEvent.setup();
    const menu = await openRowMenu(user, 'Olga Orgwide');
    await user.click(within(menu).getByRole('menuitem', { name: 'Effective access' }));
    const sheet = await screen.findByRole('dialog');
    await user.click(within(sheet).getByLabelText('Environment'));
    await user.click(await screen.findByRole('option', { name: 'prod' }));
    await user.type(within(sheet).getByLabelText('Address'), '/media/API_KEY');
    await user.click(within(sheet).getByRole('button', { name: 'Check' }));

    expect(await within(sheet).findByRole('status')).toHaveTextContent('Denied');
    // The allow, held through the organization, and the guardrail that beat it.
    const held = within(sheet).getByText('Viewer').closest('li') as HTMLElement;
    expect(held).toHaveTextContent('through organization acme');
    const guardrail = within(sheet).getByText('prod-human-only').closest('li') as HTMLElement;
    expect(guardrail).toHaveTextContent('guardrail of organization acme');
    expect(within(guardrail).getByText('Forbid')).toBeInTheDocument();
  });

  it('leaves the organization’s rows out of the last-admin check', async () => {
    const api = inAcme();
    api.access.memberships.find((mb) => mb.id === 'org-mb-1')!.roles = [{ role: 'admin' }];
    await openPage(api);
    const user = userEvent.setup();
    // Erik is still the project's only admin of its own.
    const menu = await openRowMenu(user, 'Erik Steinke');
    expect(within(menu).getByRole('menuitem', { name: 'Remove' })).toHaveAttribute(
      'aria-disabled',
      'true',
    );
  });
});

describe('project access, in the address', () => {
  it.each([
    ['users', accessPath],
    ['identities', `${accessPath}&tab=identities`],
    ['groups', `${accessPath}&tab=groups`],
  ])(
    'names the page of %s, so a reload lands on it and Previous and Back work',
    async (_, path) => {
      localStorage.setItem('hearthkey.pageSize', '10');
      await expectPagingByAddress(crowded(25), path, ['1–10 of 25', '11–20 of 25', '21–25 of 25']);
      expect(addressParams().get('tab')).toBe(new URL(path, 'http://x').searchParams.get('tab'));
    },
  );

  it('names the page of roles, built-in and custom alike', async () => {
    localStorage.setItem('hearthkey.pageSize', '10');
    // The four built-ins and twenty-one custom roles.
    await expectPagingByAddress(crowded(21), `${accessPath}&tab=roles`, [
      '1–10 of 25',
      '11–20 of 25',
      '21–25 of 25',
    ]);
  });

  it.each([
    ['users', accessPath, 'Search users', 'Beta'],
    ['roles', `${accessPath}&tab=roles`, 'Search roles', 'Beta'],
  ])(
    'keeps the %s search, replacing the entry and dropping the page',
    async (_, path, label, text) => {
      localStorage.setItem('hearthkey.pageSize', '10');
      const api = crowded(25);
      await expectSearchReplaces(
        api,
        path,
        () => screen.getByRole('searchbox', { name: label }),
        text,
        // Roles: the four built-ins before the twenty-five custom ones.
        path === accessPath
          ? { first: '1–10 of 25', second: '11–20 of 25', found: '1–10 of 12' }
          : { first: '1–10 of 29', second: '11–20 of 29', found: '1–10 of 12' },
      );
    },
  );

  it('keeps the role filter, replacing the entry and dropping the page', async () => {
    localStorage.setItem('hearthkey.pageSize', '10');
    const api = crowded(25);
    renderAppInBrowser(api, accessPath);
    const user = userEvent.setup();
    const pages = await pagesControl();
    await user.click(within(pages).getByRole('button', { name: 'Next page' }));
    await waitFor(() => expect(pages).toHaveTextContent('11–20 of 25'));
    const entries = window.history.length;

    await user.click(screen.getByRole('button', { name: 'All roles' }));
    await user.click(
      within(await screen.findByRole('menu')).getByRole('menuitemradio', { name: 'Viewer' }),
    );
    await waitFor(() => expect(pages).toHaveTextContent('1–10 of 13'));
    expect(addressParams().get('role')).toBe('viewer');
    expect(addressParams().has('cursor')).toBe(false);
    expect(window.history.length).toBe(entries);
    const last = api.find('GET', membershipsPath).at(-1)!;
    expect(last.query.get('role')).toBe('viewer');
    expect(last.query.has('cursor')).toBe(false);
  });

  it('opens on the filters the address names, ignoring a role the project lacks', async () => {
    const api = crowded(6);
    const app = renderApp(api, `${accessPath}&search=Alpha&role=viewer`);
    await waitFor(async () => expect(await pagesControl()).toHaveTextContent('1–3 of 3'));
    expect(screen.getByRole('searchbox', { name: 'Search users' })).toHaveValue('Alpha');
    expect(screen.getByRole('button', { name: 'Viewer' })).toBeInTheDocument();
    app.unmount();

    renderApp(api, `${accessPath}&role=nonesuch`);
    await waitFor(async () => expect(await pagesControl()).toHaveTextContent('1–6 of 6'));
    expect(screen.getByRole('button', { name: 'All roles' })).toBeInTheDocument();
    const asked = api.find('GET', membershipsPath).map((c) => c.query.get('role'));
    expect(asked).not.toContain('nonesuch');
  });

  it('drops the open tab’s search, filter and page on switching tab, as a new entry', async () => {
    localStorage.setItem('hearthkey.pageSize', '10');
    const api = crowded(25);
    renderAppInBrowser(api, `${accessPath}&search=Beta&role=member`);
    const user = userEvent.setup();
    const pages = await pagesControl();
    await waitFor(() => expect(pages).toHaveTextContent('1–10 of 12'));
    await user.click(within(pages).getByRole('button', { name: 'Next page' }));
    await waitFor(() => expect(pages).toHaveTextContent('11–12 of 12'));
    const before = currentAddress();
    const entries = window.history.length;

    await user.click(screen.getByRole('tab', { name: /Identities/ }));
    await screen.findByText('Alpha-robot-00');
    expect(addressParams().get('tab')).toBe('identities');
    for (const name of ['search', 'role', 'cursor']) expect(addressParams().has(name)).toBe(false);
    expect(window.history.length).toBe(entries + 1);
    expect(screen.getByRole('searchbox', { name: 'Search identities' })).toHaveValue('');
    expect(await pagesControl()).toHaveTextContent('1–10 of 25');

    // Back is the users tab, as it was.
    await historyGo(-1);
    await waitFor(() => expect(currentAddress()).toBe(before));
    await waitFor(async () => expect(await pagesControl()).toHaveTextContent('11–12 of 12'));
    expect(screen.getByRole('searchbox', { name: 'Search users' })).toHaveValue('Beta');
  });

  it('shows the first page for a cursor the server refuses', async () => {
    localStorage.setItem('hearthkey.pageSize', '10');
    await expectBadCursorDropped(crowded(25), `${accessPath}&tab=groups`, '1–10 of 25');
    expect(addressParams().get('tab')).toBe('groups');
  });
});

describe('under the pseudolocale', () => {
  afterEach(() => overwriteGetLocale(() => 'en'));

  it('takes every word on the page from the catalogue', async () => {
    overwriteGetLocale(() => 'en-XA');
    const api = seeded();
    renderApp(api, accessPath);
    await screen.findByText('Sam Whitfield');
    const text = document.body.textContent ?? '';
    expect(text).toMatch(/\[[^\]]*[À-ӿ]/);
    expect(text).not.toContain('Who can reach this project');
    expect(text).not.toContain('Nobody has been added');
  });
});
