// @vitest-environment jsdom
import { afterEach, describe, expect, it } from 'vitest';
import { screen, waitFor, within } from '@testing-library/react';
import { rememberProject } from '@/lib/project';
import { defaultProjects, fakeApi, renderApp, secretsPath } from '@/test/harness';

afterEach(() => localStorage.clear());

const inAnHour = () => new Date(Date.now() + 3_600_000).toISOString();

/** The page, without the shell's navigation, which names some of the same places. */
const page = () => within(screen.getByRole('main'));

function tile(label: string) {
  return page().getByText(label).closest('[data-slot="stat-tile"]') as HTMLElement;
}

describe('home', () => {
  it('shows a member what they reach, and nothing of the administration', async () => {
    const api = fakeApi({
      signedIn: true,
      session: { instanceRole: 'member', canCreateProjects: false },
      identities: [
        { id: 'i1', name: 'ci', clientId: 'c1', lastLoginAt: '2026-09-20T09:00:00.000Z' },
        { id: 'i2', name: 'backup', clientId: 'c2', lastLoginAt: null },
      ],
      account: {
        groups: [{ id: 'g1', slug: 'ops', name: 'Ops' }],
        projects: [
          {
            id: 'p1',
            slug: 'homelab',
            name: 'Homelab',
            roles: [{ role: 'admin', temporaryAccessEndTime: inAnHour() }],
          },
        ],
      },
    });
    const app = renderApp(api, '/');

    await screen.findByRole('heading', { name: 'Welcome back, Ada Lovelace' });
    expect(app.location().pathname).toBe('/');

    expect(tile('Projects')).toHaveTextContent('1');
    expect(tile('Projects')).toHaveTextContent('3 environments across them');
    await waitFor(() => expect(tile('Machine identities')).toHaveTextContent('2'));
    // The count is the list's total, one row asked for; which ones never
    // signed in would take the whole list, so the tile no longer says.
    expect(tile('Machine identities')).not.toHaveTextContent('signed in');
    const identityReads = api.find('GET', '/api/v1/identities');
    expect(identityReads.map((c) => c.query.get('limit'))).toEqual(['1']);
    expect(tile('Two-step verification')).toHaveTextContent('Off');
    expect(tile('Your groups')).toHaveTextContent('1');
    expect(page().queryByText('Active people')).not.toBeInTheDocument();

    const attention = screen.getByRole('heading', { name: 'Needs attention' }).parentElement!;
    expect(attention).toHaveTextContent('Your account has no second sign-in step.');
    expect(within(attention).getByRole('link', { name: 'Set one up' })).toHaveAttribute(
      'href',
      '/account#security',
    );
    expect(attention).toHaveTextContent(/Your Admin role in Homelab ends in/);

    const card = screen
      .getAllByRole('link')
      .find((a) => a.getAttribute('data-slot') === 'project-card');
    expect(card).toHaveAttribute('href', secretsPath());
    expect(page().queryByRole('link', { name: 'Invite people' })).not.toBeInTheDocument();
    expect(page().queryByRole('link', { name: /New project/ })).not.toBeInTheDocument();
    expect(api.find('GET', '/api/v1/users')).toHaveLength(0);
  });

  it('adds the instance to an admin’s view', async () => {
    const api = fakeApi({
      signedIn: true,
      account: { mfa: { totp: true, passkeys: 2 } },
      instanceSettings: { usersWithoutMfa: 3 },
      users: [
        {
          id: 'u2',
          email: 'grace@example.com',
          firstName: 'Grace',
          lastName: 'Hopper',
          status: 'invited',
          instanceRole: 'member',
        },
        {
          id: 'u3',
          email: 'alan@example.com',
          firstName: 'Alan',
          lastName: 'Turing',
          status: 'disabled',
          instanceRole: 'member',
        },
      ],
    });
    renderApp(api, '/');

    await screen.findByRole('heading', { name: 'Welcome back, Ada Lovelace' });
    await waitFor(() => expect(tile('Active people')).toHaveTextContent('1'));
    expect(tile('Active people')).toHaveTextContent('1 invited · 1 disabled');
    expect(tile('Two-step verification')).toHaveTextContent('On');
    expect(tile('Two-step verification')).toHaveTextContent('Authenticator app and 2 passkeys');

    const attention = screen.getByRole('heading', { name: 'Needs attention' }).parentElement!;
    expect(attention).not.toHaveTextContent('Your account has no second sign-in step.');
    expect(attention).toHaveTextContent('3 active people have no second sign-in step.');
    expect(attention).toHaveTextContent('1 invitation has not been accepted yet.');
    // Each count is one status asked for with one row, never the whole list.
    const userReads = api.find('GET', '/api/v1/users');
    expect(userReads.every((c) => c.query.get('limit') === '1')).toBe(true);
    expect(new Set(userReads.map((c) => c.query.get('status')))).toEqual(
      new Set(['active', 'invited', 'disabled']),
    );

    expect(screen.getByRole('link', { name: 'Invite people' })).toHaveAttribute(
      'href',
      '/admin/users',
    );
    expect(page().getByRole('link', { name: 'Instance settings' })).toBeInTheDocument();
  });

  it('puts the project last opened first, and offers the rest past six', async () => {
    const projects = defaultProjects();
    for (let i = 1; i <= 7; i++) {
      projects.push({
        id: `p-extra-${i}`,
        name: `Service ${i}`,
        slug: `service-${i}`,
        description: '',
        roles: ['viewer'],
        environments: [{ id: `e-extra-${i}`, name: 'Production', slug: 'prod' }],
      });
    }
    rememberProject('service-7');
    renderApp(fakeApi({ signedIn: true, projects }), '/');

    await screen.findByRole('heading', { name: 'Your projects' });
    const cards = screen
      .getAllByRole('link')
      .filter((a) => a.getAttribute('data-slot') === 'project-card');
    expect(cards).toHaveLength(6);
    expect(cards[0]).toHaveTextContent('Service 7');
    expect(screen.getByRole('link', { name: 'View all 8' })).toHaveAttribute('href', '/projects');
    expect(screen.getByRole('link', { name: 'Open Service 7' })).toHaveAttribute(
      'href',
      secretsPath('service-7'),
    );
  });

  it('follows nextCursor to the end for the project list, however small the pages', async () => {
    const projects = defaultProjects();
    for (let i = 1; i <= 4; i++) {
      projects.push({
        id: `p-extra-${i}`,
        name: `Service ${i}`,
        slug: `service-${i}`,
        description: '',
        roles: ['viewer'],
        environments: [],
      });
    }
    // A server that hands back two rows a page, whatever the limit asked.
    const api = fakeApi({ signedIn: true, projects, pageCap: 2 });
    renderApp(api, '/');

    await screen.findByRole('heading', { name: 'Your projects' });
    expect(tile('Projects')).toHaveTextContent('5');
    const reads = api.find('GET', '/api/v1/projects');
    expect(reads.map((c) => c.query.get('cursor') !== null)).toEqual([false, true, true]);
    expect(reads.every((c) => c.query.get('limit') === '1000')).toBe(true);
  });

  it('keeps the page when a read beside the project list fails', async () => {
    const api = fakeApi({ signedIn: true });
    api.fails('GET', '/api/v1/identities', 500, 'internal');
    renderApp(api, '/');

    await screen.findByRole('heading', { name: 'Welcome back, Ada Lovelace' });
    expect(tile('Machine identities')).toHaveTextContent('–');
    expect(tile('Projects')).toHaveTextContent('1');
  });
});
