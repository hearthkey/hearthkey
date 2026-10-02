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
  fromNow,
  groupsPath,
  pagesControl,
  renderApp,
  renderAppInBrowser,
} from '@/test/harness';
import type { FakeApi, FakeGroupRole } from '@/test/harness';

const sixDaysFromNow = () => new Date(Date.now() + 6 * 86_400_000).toISOString();

function seeded() {
  const api = fakeApi({ signedIn: true });
  api.identities.push(
    { id: 'i1', name: 'terraform-runner', clientId: 'c1', lastLoginAt: null },
    { id: 'i2', name: 'ci-deploy', clientId: 'c2', lastLoginAt: null },
  );
  api.access.people.push(
    { id: 'u1', name: 'Sam Whitfield', email: 'sam@example.com', status: 'active' },
    { id: 'u2', name: 'Dana Okafor', email: 'dana@example.com', status: 'invited' },
    { id: 'u3', name: 'Priya Raman', email: 'priya@example.com', status: 'active' },
  );
  api.access.groups.push(
    {
      id: 'g1',
      name: 'Platform',
      slug: 'platform',
      description: 'Everyone who runs shared infrastructure.',
      source: 'local',
      instanceRole: null,
      members: [
        { type: 'user', id: 'u1' },
        { type: 'user', id: 'u2' },
        { type: 'identity', id: 'i1' },
      ],
      projects: [
        {
          id: 'p1',
          slug: 'billing-service',
          name: 'Billing service',
          roles: [
            {
              id: 'r1',
              role: 'viewer',
              isTemporary: true,
              temporaryAccessEndTime: sixDaysFromNow(),
            },
          ],
        },
      ],
    },
    {
      id: 'g2',
      name: 'Ops',
      slug: 'ops',
      description: '',
      source: 'oidc',
      instanceRole: 'admin',
      members: [{ type: 'user', id: 'u3' }],
    },
  );
  return api;
}

/** A group that reaches one project, `billing-service`, holding the given roles. */
function seededReach(roles: FakeGroupRole[]) {
  const api = fakeApi({ signedIn: true });
  api.access.groups.push({
    id: 'g1',
    name: 'Platform',
    slug: 'platform',
    description: '',
    source: 'local',
    instanceRole: null,
    members: [],
    projects: [{ id: 'p1', slug: 'billing-service', name: 'Billing service', roles }],
  });
  return api;
}

async function openGroup(api: FakeApi, slug = 'platform') {
  const app = renderApp(api, groupsPath(slug));
  // The group's own heading also carries its slug (`<h2>Platform<span>platform</span></h2>`),
  // so its accessible name is "Platform platform"; the Members card heading has no such
  // suffix and is just as good a sign that the detail pane finished loading.
  await screen.findByRole('heading', { name: /^Members/ });
  return app;
}

describe('admin groups', () => {
  it('lists groups with their member counts', async () => {
    await openGroup(seeded());
    const nav = screen.getByRole('navigation', { name: 'Groups' });
    expect(within(nav).getByText('Platform')).toBeInTheDocument();
    expect(within(nav).getByText('3')).toBeInTheDocument();
    expect(within(nav).getByText('Ops')).toBeInTheDocument();
    expect(within(nav).getByText('1')).toBeInTheDocument();
  });

  it('tells users and identities apart, with identity names dir="ltr"', async () => {
    await openGroup(seeded());
    expect(screen.getByText('Sam Whitfield')).toBeInTheDocument();
    expect(screen.getByText('Dana Okafor')).toBeInTheDocument();
    expect(screen.getByText('Invited')).toBeInTheDocument();
    const identityName = screen.getByText('terraform-runner');
    expect(identityName).toHaveAttribute('dir', 'ltr');
    expect(screen.getByText('Identity')).toBeInTheDocument();
  });

  it('shows the read-only Reaches list', async () => {
    await openGroup(seeded());
    expect(screen.getByText('Billing service')).toBeInTheDocument();
    expect(screen.getByText('Viewer')).toBeInTheDocument();
    expect(screen.getByText(/left/)).toBeInTheDocument();
    expect(screen.getByText('Instance role')).toBeInTheDocument();
    expect(screen.getByText('None')).toBeInTheDocument();
    expect(
      screen.getByText(
        'Projects attach groups from their own Access page. This list is read-only here.',
      ),
    ).toBeInTheDocument();
  });

  it('marks a project reached through its organization, beside the same project reached directly, and names the owner', async () => {
    const acme = { id: 'org-acme', slug: 'acme', name: 'Acme' };
    const api = seededReach([{ id: 'r1', role: 'member' }]);
    const g = api.access.groups[0]!;
    g.organization = acme;
    g.projects!.push({
      id: 'p1',
      slug: 'billing-service',
      name: 'Billing service',
      roles: [{ id: 'r2', role: 'viewer' }],
      inherited: true,
      organization: acme,
    });
    await openGroup(api);
    const rows = screen.getAllByText('Billing service').map((el) => el.closest('tr')!);
    expect(rows).toHaveLength(2);
    expect(rows[0]).not.toHaveTextContent('Through');
    expect(rows[1]).toHaveTextContent('Through Acme');
    expect(rows[1]).toHaveTextContent('Viewer');
    expect(screen.getByText(/comes from the group's project roles there/)).toBeInTheDocument();
    expect(screen.getByRole('heading', { level: 2, name: /platform/ })).toHaveTextContent(
      'Owned by Acme',
    );
    // An organization's group holds no instance role.
    expect(screen.queryByText('Instance role')).toBeNull();
  });

  it('shows a four-hour temporary role in hours, not a day', async () => {
    const api = seededReach([
      { id: 'r1', role: 'member', isTemporary: true, temporaryAccessEndTime: fromNow(4 * 60) },
    ]);
    await openGroup(api);
    expect(screen.getByText('Developer')).toBeInTheDocument();
    expect(screen.getByText(/^\d+ hr left/)).toBeInTheDocument();
  });

  it('shows an expired role as expired, not as time left', async () => {
    const api = seededReach([
      {
        id: 'r1',
        role: 'member',
        isTemporary: true,
        temporaryAccessEndTime: fromNow(-5 * 60),
        expired: true,
      },
    ]);
    await openGroup(api);
    expect(screen.getByText(/^Expired/)).toBeInTheDocument();
    expect(screen.queryByText(/left/)).not.toBeInTheDocument();
  });

  it('shows a permanent role with no time badge at all', async () => {
    const api = seededReach([{ id: 'r1', role: 'viewer', isTemporary: false, expired: false }]);
    await openGroup(api);
    expect(screen.getByText('Viewer')).toBeInTheDocument();
    expect(screen.queryByText(/left/)).not.toBeInTheDocument();
    expect(screen.queryByText(/^Expired/)).not.toBeInTheDocument();
  });

  it('adds a member from the directory, updates the count, and leaves Reaches unchanged', async () => {
    const api = seeded();
    await openGroup(api);
    const reaches = screen.getByText('Billing service').closest('table')?.textContent;
    const user = userEvent.setup();

    await user.click(screen.getByRole('button', { name: 'Add' }));
    const dialog = await screen.findByRole('dialog');
    await user.type(within(dialog).getByLabelText('Search the directory'), 'Priya');
    const row = await within(dialog).findByText('Priya Raman');
    await user.click(within(row.closest('li')!).getByRole('button', { name: 'Add' }));

    await waitFor(() => expect(api.find('POST', '/api/v1/groups/g1/members')).toHaveLength(1));
    expect(api.find('POST', '/api/v1/groups/g1/members')[0].body).toEqual({
      subject: { type: 'user', id: 'u3' },
    });
    // Two ways to close it: the footer button and the icon in the corner; either does.
    await user.click(within(dialog).getAllByRole('button', { name: 'Close' })[0]);
    await screen.findByRole('heading', { name: 'Members 4' });
    expect(screen.getByText('Billing service').closest('table')?.textContent).toBe(reaches);
  });

  it('adds an identity as a member', async () => {
    const api = seeded();
    await openGroup(api);
    const user = userEvent.setup();
    await user.click(screen.getByRole('button', { name: 'Add' }));
    const dialog = await screen.findByRole('dialog');
    const row = within(dialog).getByText('ci-deploy').closest('li')!;
    await user.click(within(row).getByRole('button', { name: 'Add' }));
    await waitFor(() =>
      expect(api.find('POST', '/api/v1/groups/g1/members')[0].body).toEqual({
        subject: { type: 'identity', id: 'i2' },
      }),
    );
  });

  it('removes a member, updates the count, and leaves Reaches unchanged', async () => {
    const api = seeded();
    await openGroup(api);
    const reaches = screen.getByText('Billing service').closest('table')?.textContent;
    const user = userEvent.setup();
    const row = screen.getByText('Sam Whitfield').closest('tr')!;
    await user.click(within(row).getByRole('button', { name: 'Remove' }));

    await waitFor(() => expect(screen.queryByText('Sam Whitfield')).not.toBeInTheDocument());
    // The member id is "user:u1"; the colon is percent-encoded on the wire.
    expect(api.find('DELETE', '/api/v1/groups/g1/members/user%3Au1')).toHaveLength(1);
    await screen.findByRole('heading', { name: 'Members 2' });
    expect(screen.getByText('Billing service').closest('table')?.textContent).toBe(reaches);
  });

  it('searches the members on the server, by name or email', async () => {
    const api = seeded();
    await openGroup(api);
    const user = userEvent.setup();
    expect(api.find('GET', '/api/v1/groups/g1/members')[0].query.toString()).toBe('limit=50');

    await user.type(screen.getByRole('searchbox', { name: 'Search members' }), 'dana@');
    await waitFor(() => expect(screen.queryByText('Sam Whitfield')).not.toBeInTheDocument());
    expect(screen.getByText('Dana Okafor')).toBeInTheDocument();
    expect(api.find('GET', '/api/v1/groups/g1/members').at(-1)!.query.get('search')).toBe('dana@');
    // The heading still counts the whole group.
    expect(screen.getByRole('heading', { name: 'Members 3' })).toBeInTheDocument();

    await user.type(screen.getByRole('searchbox', { name: 'Search members' }), 'nobody');
    expect(await screen.findByText('No member matches.')).toBeInTheDocument();
  });

  it('shows a synced group as read-only, with no write controls', async () => {
    await openGroup(seeded(), 'ops');
    expect(screen.getByText(/Synced from OIDC/)).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Edit' })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Delete' })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Add' })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Remove' })).not.toBeInTheDocument();
  });

  it('creates a group and opens its page', async () => {
    const api = seeded();
    const app = renderApp(api, '/admin/groups');
    await screen.findByRole('heading', { name: 'Groups' });
    const user = userEvent.setup();
    await user.click(screen.getByRole('button', { name: 'New group' }));
    const dialog = await screen.findByRole('dialog');
    await user.type(within(dialog).getByLabelText('Name'), 'Media services');
    await user.click(within(dialog).getByRole('button', { name: 'Create group' }));

    await waitFor(() => expect(app.location().pathname).toBe('/admin/groups/media-services'));
    const [post] = api.find('POST', '/api/v1/groups');
    expect(post.body).toEqual({ name: 'Media services', slug: 'media-services', description: '' });
    await screen.findByRole('heading', { name: 'Members 0' });
  });

  it('edits a group', async () => {
    const api = seeded();
    await openGroup(api);
    const user = userEvent.setup();
    await user.click(screen.getByRole('button', { name: 'Edit' }));
    const dialog = await screen.findByRole('dialog');
    const description = within(dialog).getByLabelText(/^Description/);
    await user.clear(description);
    await user.type(description, 'The platform team.');
    await user.click(within(dialog).getByRole('button', { name: 'Save' }));

    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    expect(api.find('PATCH', '/api/v1/groups/g1')[0].body).toEqual({
      description: 'The platform team.',
    });
    await screen.findByText('The platform team.');
  });

  it('deletes a group through the confirm dialog', async () => {
    const api = seeded();
    const app = await openGroup(api);
    const user = userEvent.setup();
    await user.click(screen.getByRole('button', { name: 'Delete' }));
    const confirm = await screen.findByRole('alertdialog');
    await user.click(within(confirm).getByRole('button', { name: 'Delete' }));

    await waitFor(() => expect(app.location().pathname).toBe('/admin/groups'));
    expect(api.find('DELETE', '/api/v1/groups/g1')).toHaveLength(1);
    expect(screen.queryByText('Platform')).not.toBeInTheDocument();
  });

  it('shows the default error screen when the group list fails to load', async () => {
    const api = fakeApi({ signedIn: true });
    api.fails('GET', '/api/v1/groups', 403, 'permission_denied');
    renderApp(api, '/admin/groups');

    expect(await screen.findByRole('alert')).toHaveTextContent('You are not allowed to do that.');
    expect(screen.getByRole('button', { name: 'Try again' })).toBeInTheDocument();
  });

  it('shows the default error screen when one group fails to load, leaving the list', async () => {
    const api = seeded();
    api.fails('GET', '/api/v1/groups/g1', 403, 'permission_denied');
    renderApp(api, groupsPath('platform'));

    expect(await screen.findByRole('alert')).toHaveTextContent('You are not allowed to do that.');
    expect(screen.getByRole('button', { name: 'Try again' })).toBeInTheDocument();
    // The list beside it loaded fine and is still there.
    expect(screen.getByRole('navigation', { name: 'Groups' })).toBeInTheDocument();
    expect(screen.getByText('Platform')).toBeInTheDocument();
  });

  describe('the members, in the address', () => {
    afterEach(() => localStorage.clear());

    /** A group of `count` people, half of them Alpha and half Beta by name. */
    function crowded(count: number) {
      const api = seeded();
      const people = Array.from({ length: count }, (_, i) => ({
        id: `u-many-${i}`,
        name: `${i % 2 ? 'Beta' : 'Alpha'} ${String(i).padStart(2, '0')}`,
        email: `many${i}@example.com`,
        status: 'active' as const,
      }));
      api.access.people.push(...people);
      api.access.groups.push({
        id: 'g3',
        name: 'Crowd',
        slug: 'crowd',
        description: '',
        source: 'local',
        instanceRole: null,
        members: people.map((p) => ({ type: 'user' as const, id: p.id })),
      });
      return api;
    }
    const box = () => screen.getByRole('searchbox', { name: 'Search members' });

    it('names the page, so a reload lands on it and Previous and Back work', async () => {
      localStorage.setItem('hearthkey.pageSize', '10');
      await expectPagingByAddress(crowded(25), groupsPath('crowd'), [
        '1–10 of 25',
        '11–20 of 25',
        '21–25 of 25',
      ]);
    });

    it('keeps the search text, replacing the entry and dropping the page', async () => {
      localStorage.setItem('hearthkey.pageSize', '10');
      await expectSearchReplaces(crowded(25), groupsPath('crowd'), box, 'Beta', {
        first: '1–10 of 25',
        second: '11–20 of 25',
        found: '1–10 of 12',
      });
    });

    it('leaves the search behind in another group', async () => {
      renderAppInBrowser(crowded(4), `${groupsPath('crowd')}?search=Beta`);
      await waitFor(async () => expect(await pagesControl()).toHaveTextContent('1–2 of 2'));
      expect(box()).toHaveValue('Beta');
      const user = userEvent.setup();
      await user.click(screen.getByRole('link', { name: /Platform/ }));
      await screen.findByText('terraform-runner');
      expect(box()).toHaveValue('');
      expect(addressParams().has('search')).toBe(false);
    });

    it('shows the first page for a cursor the server refuses', async () => {
      localStorage.setItem('hearthkey.pageSize', '10');
      await expectBadCursorDropped(crowded(25), groupsPath('crowd'), '1–10 of 25');
    });
  });
});
