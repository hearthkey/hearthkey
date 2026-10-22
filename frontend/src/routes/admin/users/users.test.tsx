// @vitest-environment jsdom
import { afterEach, describe, expect, it } from 'vitest';
import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import {
  addressParams,
  expectBadCursorDropped,
  expectPagingByAddress,
  expectSearchReplaces,
  fakeApi,
  pagesControl,
  renderApp,
  renderAppInBrowser,
} from '@/test/harness';
import type { FakeApi } from '@/test/harness';

function seeded(opts: Parameters<typeof fakeApi>[0] = {}) {
  const api = fakeApi({ signedIn: true, mailConfigured: false, ...opts });
  api.access.groups.push({ id: 'g1', slug: 'platform', name: 'Platform' });
  api.projects.push({
    id: 'p2',
    name: 'Billing service',
    slug: 'billing-service',
    description: '',
    roles: ['admin'],
    environments: [{ id: 'e4', name: 'Production', slug: 'prod' }],
  });
  api.users.push(
    {
      id: 'u-dana',
      email: 'dana@example.com',
      firstName: '',
      lastName: '',
      status: 'invited',
      instanceRole: 'member',
      groups: ['g1'],
      inviteExpiresAt: '2026-09-15T10:00:00.000Z',
    },
    {
      id: 'u-sam',
      email: 'sam@example.com',
      firstName: 'Sam',
      lastName: 'Whitfield',
      status: 'active',
      instanceRole: 'member',
      mfa: { totp: true },
      lastLoginAt: '2026-09-18T10:00:00.000Z',
    },
    {
      id: 'u-priya',
      email: 'priya@example.com',
      firstName: 'Priya',
      lastName: 'Raman',
      status: 'active',
      instanceRole: 'member',
      lastLoginAt: '2026-09-14T10:00:00.000Z',
    },
    {
      id: 'u-lee',
      email: 'lee@example.com',
      firstName: 'Lee',
      lastName: 'Marchetti',
      status: 'disabled',
      instanceRole: 'member',
      lastLoginAt: '2026-08-30T10:00:00.000Z',
    },
  );
  return api;
}

async function openPage(api: FakeApi) {
  const app = renderApp(api, '/admin/users');
  await screen.findByRole('heading', { name: 'Users' });
  return app;
}

/** Opens a dropdown menu from its trigger and waits for it to actually be
 * there before anything tries to click one of its items. */
async function openMenu(user: ReturnType<typeof userEvent.setup>, trigger: HTMLElement) {
  await user.click(trigger);
  return screen.findByRole('menu');
}

async function openRowMenu(user: ReturnType<typeof userEvent.setup>, name: string) {
  return openMenu(user, screen.getByRole('button', { name: `Actions for ${name}` }));
}

// The rows-per-page choice is stored for the browser; no test inherits one.
afterEach(() => localStorage.clear());

describe('admin users', () => {
  it('lists everyone, including the caller, with status counts and groups', async () => {
    await openPage(seeded());
    // The caller (an active admin) plus Sam and Priya are active; Dana is invited, Lee disabled.
    expect(screen.getByText('3 active · 1 invited · 1 disabled')).toBeInTheDocument();
    expect(screen.getByText('Ada Lovelace')).toBeInTheDocument();
    expect(screen.getByText('(you)')).toBeInTheDocument();
    expect(screen.getByText('Not set yet')).toBeInTheDocument();
    expect(screen.getByText('Platform')).toBeInTheDocument();
    expect(screen.getByText('App')).toBeInTheDocument(); // Sam's authenticator
    // A community server where nobody belongs to an organization: no column for one.
    expect(screen.queryByRole('columnheader', { name: 'Organization' })).toBeNull();
  });

  it('asks the server for one page, and counts each status with one row', async () => {
    const api = seeded();
    await openPage(api);
    const pages = api.find('GET', '/api/v1/users').filter((c) => c.query.get('limit') !== '1');
    expect(pages).toHaveLength(1);
    expect(pages[0].query.toString()).toBe('limit=50');
    const counts = api.find('GET', '/api/v1/users').filter((c) => c.query.get('limit') === '1');
    expect(counts.map((c) => c.query.get('status')).sort()).toEqual([
      'active',
      'disabled',
      'invited',
    ]);
  });

  it('leaves "None" a plain dash when nothing requires two-step verification', async () => {
    await openPage(seeded());
    const priyaRow = screen.getByText('Priya Raman').closest('tr')!;
    expect(within(priyaRow).queryByText('None')).not.toBeInTheDocument();
  });

  it('highlights "None" once the instance requires two-step of everyone without a factor', async () => {
    await openPage(seeded({ requireMfa: 'everyone' }));
    const priyaRow = screen.getByText('Priya Raman').closest('tr')!;
    expect(within(priyaRow).getByText('None')).toBeInTheDocument();
    // Sam already has a factor, so he is never flagged.
    const samRow = screen.getByText('Sam Whitfield').closest('tr')!;
    expect(within(samRow).queryByText('None')).not.toBeInTheDocument();
  });

  // The list is the page; the instance settings and the group list are garnish
  // beside it, and neither may take the page down with it.
  it('still lists everyone when the instance settings cannot be read', async () => {
    const api = seeded({ requireMfa: 'everyone' });
    api.fails('GET', '/api/v1/instance/settings');
    await openPage(api);
    expect(screen.getByText('3 active · 1 invited · 1 disabled')).toBeInTheDocument();
    expect(screen.getByText('Sam Whitfield')).toBeInTheDocument();
    // Without the policy nothing is known to require a second step, so the
    // highlight falls back to the plain dash it would otherwise be.
    const priyaRow = screen.getByText('Priya Raman').closest('tr')!;
    expect(within(priyaRow).queryByText('None')).not.toBeInTheDocument();
    expect(within(priyaRow).getAllByText('–').length).toBeGreaterThan(0);
  });

  it('says so in the invite dialog when the groups cannot be read', async () => {
    const api = seeded();
    api.fails('GET', '/api/v1/groups');
    await openPage(api);
    expect(screen.getByText('Sam Whitfield')).toBeInTheDocument();

    const user = userEvent.setup();
    await user.click(screen.getByRole('button', { name: 'Invite user' }));
    const dialog = await screen.findByRole('dialog');
    expect(
      await within(dialog).findByText(
        'The groups could not be loaded, so none can be chosen here.',
      ),
    ).toBeInTheDocument();
    // The rest of the invite still works: the email field and the submit are there.
    expect(within(dialog).getByLabelText('Email')).toBeInTheDocument();
    expect(within(dialog).getByRole('button', { name: 'Create invitation' })).toBeInTheDocument();
  });

  it('requires two-step only of admins when the policy says "admins"', async () => {
    await openPage(seeded({ requireMfa: 'admins' }));
    // Priya is a member, so she is not flagged; the caller is an admin, so they are.
    const priyaRow = screen.getByText('Priya Raman').closest('tr')!;
    expect(within(priyaRow).queryByText('None')).not.toBeInTheDocument();
    const selfRow = screen.getByText('Ada Lovelace').closest('tr')!;
    expect(within(selfRow).getByText('None')).toBeInTheDocument();
  });

  it('searches and filters by status', async () => {
    const api = seeded();
    await openPage(api);
    const user = userEvent.setup();

    await user.type(screen.getByRole('searchbox', { name: 'Search users' }), 'sam');
    await waitFor(() => expect(screen.queryByText('Priya Raman')).not.toBeInTheDocument());
    expect(screen.getByText('Sam Whitfield')).toBeInTheDocument();
    // The server does the searching, on what was typed once it settled.
    const searched = api.find('GET', '/api/v1/users').filter((c) => c.query.has('search'));
    expect(searched.at(-1)!.query.get('search')).toBe('sam');
    expect(searched.length).toBeLessThan(3);
    await user.clear(screen.getByRole('searchbox', { name: 'Search users' }));

    const menu = await openMenu(user, screen.getByRole('button', { name: 'All statuses' }));
    await user.click(within(menu).getByRole('menuitemradio', { name: 'Disabled' }));
    await waitFor(() => expect(screen.queryByText('Sam Whitfield')).not.toBeInTheDocument());
    expect(screen.getByText('Lee Marchetti')).toBeInTheDocument();
    const last = api.find('GET', '/api/v1/users').at(-1)!;
    expect(last.query.get('status')).toBe('disabled');
    expect(last.query.has('search')).toBe(false);
  });

  it('invites a user, and the link is never kept in the query cache once the dialog closes', async () => {
    const api = seeded();
    const app = await openPage(api);
    const user = userEvent.setup();

    await user.click(screen.getByRole('button', { name: 'Invite user' }));
    const dialog = await screen.findByRole('dialog');
    await user.type(within(dialog).getByLabelText('Email'), 'jamie@example.com');
    await user.click(within(dialog).getByRole('radio', { name: 'Admin' }));

    let menu = await openMenu(user, within(dialog).getByRole('button', { name: 'Add a group' }));
    await user.click(within(menu).getByRole('menuitem', { name: 'Platform' }));
    expect(within(dialog).getByText('Platform')).toBeInTheDocument();

    menu = await openMenu(user, within(dialog).getByRole('button', { name: 'Add a project' }));
    await user.click(within(menu).getByRole('menuitem', { name: 'Billing service' }));

    await user.click(within(dialog).getByRole('button', { name: 'Create invitation' }));

    await screen.findByRole('heading', { name: /Invitation for/ });
    const [post] = api.find('POST', '/api/v1/users');
    expect(post.body).toEqual({
      email: 'jamie@example.com',
      instanceRole: 'admin',
      groups: ['g1'],
      projects: [{ project: 'billing-service', roles: ['member'] }],
      sendMail: true,
    });
    expect(screen.getByText(/no mail set up/)).toBeInTheDocument();
    const link = screen.getByText(/^hki_/);
    expect(link).toBeInTheDocument();
    const linkText = link.textContent!;

    await user.click(screen.getByRole('button', { name: 'Done' }));
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    expect(document.body.textContent).not.toContain(linkText);
    const cached = app.queryClient
      .getQueryCache()
      .getAll()
      .some((q) => JSON.stringify(q.state.data ?? '').includes(linkText));
    expect(cached).toBe(false);
  });

  it('says a link was sent once mail is configured', async () => {
    const api = seeded({ mailConfigured: true });
    await openPage(api);
    const user = userEvent.setup();
    await user.click(screen.getByRole('button', { name: 'Invite user' }));
    const dialog = await screen.findByRole('dialog');
    await user.type(within(dialog).getByLabelText('Email'), 'jamie@example.com');
    await user.click(within(dialog).getByRole('button', { name: 'Create invitation' }));
    await screen.findByText(/Sent to/);
  });

  it("resends an invitation and copies a new link, each replacing the invitation's token", async () => {
    const api = seeded();
    await openPage(api);
    const user = userEvent.setup();

    let menu = await openRowMenu(user, 'dana@example.com');
    await user.click(within(menu).getByRole('menuitem', { name: 'Resend invite' }));
    await screen.findByRole('heading', { name: /Invitation for/ });
    let [call] = api.find('POST', '/api/v1/users/u-dana:resend-invite');
    expect(call.body).toEqual({ sendMail: true });
    await user.click(screen.getByRole('button', { name: 'Done' }));

    menu = await openRowMenu(user, 'dana@example.com');
    await user.click(within(menu).getByRole('menuitem', { name: 'Copy new link' }));
    await screen.findByRole('heading', { name: /Invitation for/ });
    [call] = api.find('POST', '/api/v1/users/u-dana:resend-invite').slice(-1);
    expect(call.body).toEqual({ sendMail: false });
  });

  it('cancels a pending invitation', async () => {
    const api = seeded();
    await openPage(api);
    const user = userEvent.setup();
    const menu = await openRowMenu(user, 'dana@example.com');
    await user.click(within(menu).getByRole('menuitem', { name: 'Cancel invitation' }));
    const confirm = await screen.findByRole('alertdialog');
    await user.click(within(confirm).getByRole('button', { name: 'Cancel invitation' }));
    await waitFor(() => expect(screen.queryByText('dana@example.com')).not.toBeInTheDocument());
    expect(api.find('DELETE', '/api/v1/users/u-dana')[0].query.get('confirm')).toBe(
      'dana@example.com',
    );
  });

  it("changes a user's instance role", async () => {
    const api = seeded();
    await openPage(api);
    const user = userEvent.setup();
    const menu = await openRowMenu(user, 'Sam Whitfield');
    await user.click(within(menu).getByRole('menuitem', { name: 'Change instance role' }));
    const dialog = await screen.findByRole('dialog');
    await user.click(within(dialog).getByRole('radio', { name: 'Admin' }));
    await user.click(within(dialog).getByRole('button', { name: 'Save' }));
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    const [patch] = api.find('PATCH', '/api/v1/users/u-sam');
    expect(patch.body).toEqual({ instanceRole: 'admin' });
  });

  it('names the organization that owns a person in its own column, and offers no role change', async () => {
    const api = seeded();
    api.users.push({
      id: 'u-olive',
      email: 'olive@acme.example',
      firstName: 'Olive',
      lastName: 'Owned',
      status: 'active',
      instanceRole: null,
      organization: { id: 'org-acme', slug: 'acme', name: 'Acme' },
    });
    await openPage(api);
    const row = (await screen.findByText('Olive Owned')).closest('tr')!;
    // Name, email, then the organization: Acme for Olive, a dash for Sam.
    expect(screen.getAllByRole('columnheader')[2]).toHaveTextContent('Organization');
    expect(within(row).getAllByRole('cell')[2]).toHaveTextContent('Acme');
    expect(row).not.toHaveTextContent('Member');
    const sam = (await screen.findByText('Sam Whitfield')).closest('tr')!;
    expect(within(sam).getAllByRole('cell')[2]).toHaveTextContent(/^–$/);
    const user = userEvent.setup();
    const menu = await openRowMenu(user, 'Olive Owned');
    expect(within(menu).queryByRole('menuitem', { name: 'Change instance role' })).toBeNull();
    expect(
      within(menu).getByRole('menuitem', { name: 'Send password reset link' }),
    ).toBeInTheDocument();
  });

  it('sends a password reset link from the same result dialog', async () => {
    const api = seeded();
    await openPage(api);
    const user = userEvent.setup();
    const menu = await openRowMenu(user, 'Sam Whitfield');
    await user.click(within(menu).getByRole('menuitem', { name: 'Send password reset link' }));
    await screen.findByRole('heading', { name: /Password reset link for/ });
    const [post] = api.find('POST', '/api/v1/users/u-sam:reset-password');
    expect(post.body).toEqual({ sendMail: true });
  });

  it("resets two-step verification with the administrator's warning", async () => {
    const api = seeded();
    await openPage(api);
    const user = userEvent.setup();
    const menu = await openRowMenu(user, 'Sam Whitfield');
    await user.click(within(menu).getByRole('menuitem', { name: 'Reset two-step verification' }));
    const confirm = await screen.findByRole('alertdialog');
    expect(
      within(confirm).getByText(/removes their authenticator, passkeys and recovery codes/),
    ).toBeInTheDocument();
    expect(within(confirm).getByText('Sam')).toBeInTheDocument();
    await user.click(within(confirm).getByRole('button', { name: 'Reset two-step verification' }));
    await waitFor(() => expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument());
    expect(api.find('POST', '/api/v1/users/u-sam:reset-mfa')).toHaveLength(1);
  });

  it('disables and enables a user', async () => {
    const api = seeded();
    await openPage(api);
    const user = userEvent.setup();
    let menu = await openRowMenu(user, 'Sam Whitfield');
    await user.click(within(menu).getByRole('menuitem', { name: 'Disable' }));
    let confirm = await screen.findByRole('alertdialog');
    await user.click(within(confirm).getByRole('button', { name: 'Disable' }));
    await waitFor(() => expect(api.find('PATCH', '/api/v1/users/u-sam')).toHaveLength(1));
    expect(api.find('PATCH', '/api/v1/users/u-sam')[0].body).toEqual({ status: 'disabled' });

    menu = await openRowMenu(user, 'Sam Whitfield');
    await user.click(within(menu).getByRole('menuitem', { name: 'Enable' }));
    confirm = await screen.findByRole('alertdialog');
    await user.click(within(confirm).getByRole('button', { name: 'Enable' }));
    await waitFor(() => expect(api.find('PATCH', '/api/v1/users/u-sam')).toHaveLength(2));
    expect(api.find('PATCH', '/api/v1/users/u-sam')[1].body).toEqual({ status: 'active' });
  });

  it('deletes a user, offering "Disable instead" and needing the email typed', async () => {
    const api = seeded();
    await openPage(api);
    const user = userEvent.setup();
    const menu = await openRowMenu(user, 'Sam Whitfield');
    await user.click(within(menu).getByRole('menuitem', { name: 'Delete…' }));
    const confirm = await screen.findByRole('alertdialog');
    const deleteButton = within(confirm).getByRole('button', { name: 'Delete' });
    expect(deleteButton).toBeDisabled();
    await user.type(within(confirm).getByLabelText(/sam@example.com/), 'sam@example.com');
    expect(deleteButton).toBeEnabled();
    await user.click(deleteButton);
    await waitFor(() => expect(screen.queryByText('sam@example.com')).not.toBeInTheDocument());
    expect(api.find('DELETE', '/api/v1/users/u-sam')[0].query.get('confirm')).toBe(
      'sam@example.com',
    );
  });

  it('offers "Disable instead" from the delete dialog', async () => {
    const api = seeded();
    await openPage(api);
    const user = userEvent.setup();
    const menu = await openRowMenu(user, 'Sam Whitfield');
    await user.click(within(menu).getByRole('menuitem', { name: 'Delete…' }));
    const confirm = await screen.findByRole('alertdialog');
    await user.click(within(confirm).getByRole('button', { name: 'Disable instead' }));
    await waitFor(() => expect(api.find('PATCH', '/api/v1/users/u-sam')).toHaveLength(1));
    expect(api.find('PATCH', '/api/v1/users/u-sam')[0].body).toEqual({ status: 'disabled' });
    expect(api.find('DELETE', '/api/v1/users/u-sam')).toHaveLength(0);
  });

  it('leaves disable, delete and reset two-step off your own row', async () => {
    await openPage(seeded());
    const user = userEvent.setup();
    const menu = await openRowMenu(user, 'Ada Lovelace');
    expect(within(menu).queryByRole('menuitem', { name: 'Disable' })).not.toBeInTheDocument();
    expect(within(menu).queryByRole('menuitem', { name: 'Delete…' })).not.toBeInTheDocument();
    expect(
      within(menu).queryByRole('menuitem', { name: 'Reset two-step verification' }),
    ).not.toBeInTheDocument();
    expect(
      within(menu).getByRole('menuitem', { name: 'Change instance role' }),
    ).toBeInTheDocument();
  });

  it('opens a detail sheet with the groups a person is in', async () => {
    await openPage(seeded());
    const user = userEvent.setup();
    await user.click(screen.getByText('Sam Whitfield'));
    const sheet = await screen.findByRole('dialog');
    expect(within(sheet).getByText('sam@example.com')).toBeInTheDocument();
    expect(within(sheet).getByText('Not in a group.')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Close' }));
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
  });

  it('pages the user list and starts again at the first page on a search', async () => {
    const users = Array.from({ length: 30 }, (_, i) => ({
      id: `u-page-${i}`,
      email: `person${String(i).padStart(2, '0')}@example.com`,
      firstName: 'Person',
      lastName: String(i).padStart(2, '0'),
      status: 'active' as const,
      instanceRole: 'member' as const,
    }));
    localStorage.setItem('hearthkey.pageSize', '25');
    const api = fakeApi({ signedIn: true, users });
    renderApp(api, '/admin/users');
    const user = userEvent.setup();

    const pages = await screen.findByRole('navigation', { name: 'Pages' });
    // Thirty people and the signed-in admin, at the size stored from before.
    expect(pages).toHaveTextContent('1–25 of 31');
    await user.click(within(pages).getByRole('button', { name: 'Next page' }));
    await waitFor(() => expect(pages).toHaveTextContent('26–31 of 31'));
    expect(within(pages).getByRole('button', { name: 'Next page' })).toBeDisabled();
    const second = api.find('GET', '/api/v1/users').at(-1)!;
    expect(second.query.get('limit')).toBe('25');
    expect(second.query.get('cursor')).toBeTruthy();

    // A search starts again at the first page, without the cursor.
    await user.type(screen.getByRole('searchbox', { name: 'Search users' }), 'person0');
    await waitFor(() => expect(pages).toHaveTextContent('1–10 of 10'));
    expect(screen.getByText('person00@example.com')).toBeInTheDocument();
    const searched = api.find('GET', '/api/v1/users').at(-1)!;
    expect(searched.query.get('search')).toBe('person0');
    expect(searched.query.has('cursor')).toBe(false);

    // Previous comes back to the page before.
    await user.clear(screen.getByRole('searchbox', { name: 'Search users' }));
    await waitFor(() => expect(pages).toHaveTextContent('1–25 of 31'));
    await user.click(within(pages).getByRole('button', { name: 'Next page' }));
    await waitFor(() => expect(pages).toHaveTextContent('26–31 of 31'));
    await user.click(within(pages).getByRole('button', { name: 'Previous page' }));
    await waitFor(() => expect(pages).toHaveTextContent('1–25 of 31'));
  });

  describe('in the address', () => {
    const people = (count: number, status: (i: number) => 'active' | 'disabled' = () => 'active') =>
      fakeApi({
        signedIn: true,
        users: Array.from({ length: count }, (_, i) => ({
          id: `u-page-${i}`,
          email: `person${String(i).padStart(2, '0')}@example.com`,
          firstName: 'Person',
          lastName: String(i).padStart(2, '0'),
          status: status(i),
          instanceRole: 'member' as const,
        })),
      });

    it('names the page, so a reload lands on it and Previous and Back work', async () => {
      localStorage.setItem('hearthkey.pageSize', '10');
      // Twenty-four people and the signed-in admin.
      await expectPagingByAddress(people(24), '/admin/users', [
        '1–10 of 25',
        '11–20 of 25',
        '21–25 of 25',
      ]);
    });

    it('keeps the search text, replacing the entry and dropping the page', async () => {
      localStorage.setItem('hearthkey.pageSize', '10');
      await expectSearchReplaces(
        people(24),
        '/admin/users',
        () => screen.getByRole('searchbox', { name: 'Search users' }),
        'person1',
        { first: '1–10 of 25', second: '11–20 of 25', found: '1–10 of 10' },
      );
    });

    it('keeps the status, replacing the entry and dropping the page', async () => {
      localStorage.setItem('hearthkey.pageSize', '10');
      const api = people(24, (i) => (i < 4 ? 'disabled' : 'active'));
      renderAppInBrowser(api, '/admin/users');
      const user = userEvent.setup();
      const pages = await pagesControl();
      await user.click(within(pages).getByRole('button', { name: 'Next page' }));
      await waitFor(() => expect(pages).toHaveTextContent('11–20 of 25'));
      const entries = window.history.length;

      const menu = await openMenu(user, screen.getByRole('button', { name: 'All statuses' }));
      await user.click(within(menu).getByRole('menuitemradio', { name: 'Disabled' }));
      await waitFor(() => expect(pages).toHaveTextContent('1–4 of 4'));
      expect(addressParams().get('status')).toBe('disabled');
      expect(addressParams().has('cursor')).toBe(false);
      expect(window.history.length).toBe(entries);
      expect(api.find('GET', '/api/v1/users').at(-1)!.query.has('cursor')).toBe(false);
    });

    it('opens on the status the address names, and ignores one it does not know', async () => {
      const api = people(6, (i) => (i < 2 ? 'disabled' : 'active'));
      const app = renderApp(api, '/admin/users?status=disabled');
      const pages = await pagesControl();
      await waitFor(() => expect(pages).toHaveTextContent('1–2 of 2'));
      expect(screen.getByRole('button', { name: 'Disabled' })).toBeInTheDocument();
      app.unmount();

      renderApp(api, '/admin/users?status=sleeping');
      await waitFor(async () => expect(await pagesControl()).toHaveTextContent('1–7 of 7'));
      expect(screen.getByRole('button', { name: 'All statuses' })).toBeInTheDocument();
    });

    it('shows the first page for a cursor the server refuses', async () => {
      localStorage.setItem('hearthkey.pageSize', '10');
      await expectBadCursorDropped(people(24), '/admin/users', '1–10 of 25');
    });
  });
});
