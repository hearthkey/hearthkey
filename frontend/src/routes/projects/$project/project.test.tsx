// @vitest-environment jsdom
// The project layout: the switcher in the breadcrumb and the sidebar's three
// sections, exercised through the real router.
import { afterEach, describe, expect, it } from 'vitest';
import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { defaultProjects, fakeApi, renderApp, secretsPath } from '@/test/harness';
import type { FakeProject } from '@/test/harness';

afterEach(() => localStorage.clear());

/** A viewer's rules: secrets and reading, but nothing about who has access. */
const viewer = [
  { subject: 'secrets', action: ['describeSecret', 'readValue'] },
  { subject: 'secret-folders', action: ['read'] },
  { subject: 'environments', action: ['read'] },
];

function threeProjects(): FakeProject[] {
  const projects = defaultProjects();
  projects.push(
    {
      id: 'p2',
      name: 'Billing service',
      slug: 'billing-service',
      description: 'Stripe, the ledger database and the invoice renderer.',
      roles: ['admin'],
      environments: [
        { id: 'e4', name: 'Development', slug: 'dev' },
        { id: 'e5', name: 'Production', slug: 'prod' },
      ],
    },
    {
      id: 'p3',
      name: 'Platform',
      slug: 'platform',
      description: 'Shared infrastructure credentials.',
      roles: ['member'],
      permissions: viewer,
      environments: [{ id: 'e6', name: 'Production', slug: 'prod' }],
    },
  );
  return projects;
}

async function openSwitcher(path: string) {
  const api = fakeApi({ signedIn: true, projects: threeProjects() });
  const app = renderApp(api, path);
  const user = userEvent.setup();
  const trigger = await screen.findByRole('button', { name: 'Homelab' });
  await user.click(trigger);
  const menu = await screen.findByRole('menu');
  return { api, app, user, trigger, menu };
}

describe('the project switcher', () => {
  it('keeps the page when the caller can see it there', async () => {
    const { app, user, menu } = await openSwitcher('/projects/homelab/access');
    await user.click(within(menu).getByRole('menuitemradio', { name: /Billing service/ }));
    await waitFor(() => expect(app.location().pathname).toBe('/projects/billing-service/access'));
  });

  it("falls back to the project's secrets when the page is not theirs to see", async () => {
    const { app, user, menu } = await openSwitcher('/projects/homelab/access');
    await user.click(within(menu).getByRole('menuitemradio', { name: /Platform/ }));
    await waitFor(() => expect(app.location().pathname).toBe(secretsPath('platform')));
  });

  it('lands on the first environment, never the one being left', async () => {
    const { app, user, menu } = await openSwitcher(secretsPath('homelab'));
    await user.click(within(menu).getByRole('menuitemradio', { name: /Billing service/ }));
    await waitFor(() => expect(app.location().pathname).toBe(secretsPath('billing-service')));
  });

  it('marks the project being viewed and shows the role in each', async () => {
    const { menu } = await openSwitcher(secretsPath());
    expect(within(menu).getByRole('menuitemradio', { name: /Homelab/ })).toHaveAttribute(
      'aria-checked',
      'true',
    );
    expect(within(menu).getByRole('menuitemradio', { name: /Platform/ })).toHaveTextContent(
      'Developer',
    );
    expect(within(menu).getByRole('menuitemradio', { name: /Homelab/ })).toHaveTextContent('Admin');
  });

  it('is one tab stop and opens from the keyboard', async () => {
    const api = fakeApi({ signedIn: true, projects: threeProjects() });
    renderApp(api, secretsPath());
    const user = userEvent.setup();
    const trigger = await screen.findByRole('button', { name: 'Homelab' });

    for (const key of ['{Enter}', ' ', '{ArrowDown}']) {
      trigger.focus();
      await user.keyboard(key);
      expect(await screen.findByRole('menu')).toBeInTheDocument();
      await user.keyboard('{Escape}');
      await waitFor(() => expect(screen.queryByRole('menu')).not.toBeInTheDocument());
    }

    // The crumb is one stop: tabbing from the mark reaches it, and the next
    // stop is past it rather than inside it.
    screen.getByRole('link', { name: 'Hearthkey home' }).focus();
    await user.tab();
    expect(document.activeElement).toBe(trigger);
  });

  it('reaches a project by typing', async () => {
    const { user, menu } = await openSwitcher(secretsPath());
    const search = within(menu).getByRole('searchbox', { name: 'Find a project' });
    expect(document.activeElement).toBe(search);
    await user.keyboard('bil');
    await waitFor(() =>
      expect(
        within(menu).queryByRole('menuitemradio', { name: /Homelab/ }),
      ).not.toBeInTheDocument(),
    );
    expect(
      within(menu).getByRole('menuitemradio', { name: /Billing service/ }),
    ).toBeInTheDocument();
  });

  it('says so when nothing matches', async () => {
    const { user, menu } = await openSwitcher(secretsPath());
    await user.keyboard('zzz');
    expect(await within(menu).findByText('No project matches.')).toBeInTheDocument();
  });

  it('offers New project only to someone who may create one', async () => {
    const { menu } = await openSwitcher(secretsPath());
    expect(within(menu).getByRole('menuitem', { name: 'New project' })).toBeInTheDocument();

    const api = fakeApi({
      signedIn: true,
      session: { canCreateProjects: false },
      projects: threeProjects(),
    });
    renderApp(api, secretsPath());
    const user = userEvent.setup();
    await user.click(await screen.findByRole('button', { name: 'Homelab' }));
    const second = await screen.findAllByRole('menu');
    expect(
      within(second[second.length - 1]).queryByRole('menuitem', { name: 'New project' }),
    ).not.toBeInTheDocument();
  });
});

describe('a project that enforces two-step verification', () => {
  // Every route under such a project answers this to a session that signed in
  // with a password alone, so it lands on the layout, not on one page.
  it('says what is wrong and points at the account, instead of a generic error', async () => {
    const api = fakeApi({ signedIn: true });
    api.fails('GET', '/api/v1/projects/homelab', 403, 'mfa_required_for_project');
    renderApp(api, '/projects/homelab/settings');

    expect(
      await screen.findByRole('heading', { name: 'This project needs two-step verification' }),
    ).toBeInTheDocument();
    expect(screen.getByRole('link', { name: /security settings/ })).toHaveAttribute(
      'href',
      '/account#security',
    );
    // Not the generic screen: retrying the same sign-in would fail the same way.
    expect(screen.queryByRole('button', { name: 'Try again' })).not.toBeInTheDocument();
  });

  it('still shows the generic screen for any other refusal', async () => {
    const api = fakeApi({ signedIn: true });
    api.fails('GET', '/api/v1/projects/homelab', 403, 'permission_denied');
    renderApp(api, '/projects/homelab/settings');

    expect(await screen.findByRole('alert')).toHaveTextContent('You are not allowed to do that.');
    expect(screen.queryByText('This project needs two-step verification')).not.toBeInTheDocument();
  });
});

describe('the sidebar', () => {
  it('heads the first section with the project and lists its pages', async () => {
    const api = fakeApi({ signedIn: true, projects: threeProjects() });
    renderApp(api, secretsPath());
    const nav = await screen.findByRole('navigation', { name: 'Sections' });
    expect(within(nav).getByText('Homelab')).toBeInTheDocument();
    // Roles are a tab of Access Control, not a page of their own.
    expect(
      within(nav)
        .getAllByRole('link')
        .map((link) => link.textContent),
    ).toEqual(expect.arrayContaining(['Secrets', 'Access Control', 'Settings']));
    expect(within(nav).queryByRole('link', { name: 'Roles' })).not.toBeInTheDocument();
    expect(within(nav).getByText('Instance')).toBeInTheDocument();
    expect(within(nav).getByRole('link', { name: 'Identities' })).toBeInTheDocument();
  });

  it('leaves out the pages the caller cannot reach in this project', async () => {
    const api = fakeApi({ signedIn: true, projects: threeProjects() });
    renderApp(api, secretsPath('platform'));
    const nav = await screen.findByRole('navigation', { name: 'Sections' });
    await waitFor(() =>
      expect(within(nav).queryByRole('link', { name: 'Access Control' })).not.toBeInTheDocument(),
    );
    expect(within(nav).queryByRole('link', { name: 'Settings' })).not.toBeInTheDocument();
    expect(within(nav).getByRole('link', { name: 'Secrets' })).toBeInTheDocument();
  });

  it('shows Administration to an instance admin only', async () => {
    const admin = fakeApi({ signedIn: true });
    const first = renderApp(admin, secretsPath());
    const adminNav = await screen.findByRole('navigation', { name: 'Sections' });
    expect(within(adminNav).getByText('Administration')).toBeInTheDocument();
    expect(within(adminNav).getByRole('link', { name: 'Users' })).toBeInTheDocument();
    first.unmount();

    const member = fakeApi({ signedIn: true, session: { instanceRole: 'member' } });
    renderApp(member, secretsPath());
    const nav = await screen.findByRole('navigation', { name: 'Sections' });
    expect(within(nav).queryByText('Administration')).not.toBeInTheDocument();
    expect(within(nav).queryByRole('link', { name: 'Users' })).not.toBeInTheDocument();
    expect(within(nav).getByText('Instance')).toBeInTheDocument();
  });

  it('turns a non-admin away from an administration address', async () => {
    const member = fakeApi({ signedIn: true, session: { instanceRole: 'member' } });
    const app = renderApp(member, '/admin/users');
    await waitFor(() => expect(app.location().pathname).toBe(secretsPath()));
  });

  it('keeps the last project in reach from a page outside every project', async () => {
    const api = fakeApi({ signedIn: true, projects: threeProjects() });
    const first = renderApp(api, secretsPath('billing-service'));
    await screen.findByRole('navigation', { name: 'Sections' });
    first.unmount();

    renderApp(api, '/identities');
    const nav = await screen.findByRole('navigation', { name: 'Sections' });
    await waitFor(() => expect(within(nav).getByText('Billing service')).toBeInTheDocument());
    // Outside a project there is no project crumb.
    const crumbs = screen.getByRole('navigation', { name: 'breadcrumb' });
    expect(
      within(crumbs).queryByRole('button', { name: 'Billing service' }),
    ).not.toBeInTheDocument();
  });
});
