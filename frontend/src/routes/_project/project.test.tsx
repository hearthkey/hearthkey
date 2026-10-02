// @vitest-environment jsdom
// The project layout: the switcher in the breadcrumb and the sidebar's three
// sections, exercised through the real router.
import { afterEach, describe, expect, it } from 'vitest';
import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { lastProject, rememberProject, resumeWindowMs } from '@/lib/project';
import {
  defaultProjects,
  fakeApi,
  renderApp,
  renderAppInBrowser,
  secretsPath,
} from '@/test/harness';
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

/** Three projects, Platform one this session may not open for want of a second step. */
function withLockedPlatform(): FakeProject[] {
  return threeProjects().map((p) =>
    p.slug === 'platform'
      ? {
          ...p,
          organization: { id: 'o1', slug: 'acme', name: 'Acme' },
          mfaRequiredBy: 'organization' as const,
          mfaRequired: true,
        }
      : p,
  );
}

async function openSwitcher(path: string, projects = threeProjects()) {
  const api = fakeApi({ signedIn: true, projects });
  const app = renderApp(api, path);
  const user = userEvent.setup();
  const trigger = await screen.findByRole('button', { name: 'Homelab' });
  await user.click(trigger);
  const menu = await screen.findByRole('menu');
  return { api, app, user, trigger, menu };
}

describe('the project switcher', () => {
  it('keeps the page when the caller can see it there', async () => {
    const { app, user, menu } = await openSwitcher('/access?project=homelab');
    await user.click(within(menu).getByRole('menuitemradio', { name: /Billing service/ }));
    await waitFor(() => expect(app.location().href).toBe('/access?project=billing-service'));
  });

  it('starts the page again with the chosen project', async () => {
    const { app, user, menu } = await openSwitcher('/project-settings?project=homelab');
    expect(screen.getByLabelText('Name')).toHaveValue('Homelab');
    await user.click(within(menu).getByRole('menuitemradio', { name: /Billing service/ }));
    await waitFor(() =>
      expect(app.location().href).toBe('/project-settings?project=billing-service'),
    );
    await waitFor(() => expect(screen.getByLabelText('Name')).toHaveValue('Billing service'));
    expect(screen.getByLabelText('Slug')).toHaveValue('billing-service');
  });

  it("falls back to the project's secrets when the page is not theirs to see", async () => {
    const { app, user, menu } = await openSwitcher('/access?project=homelab');
    await user.click(within(menu).getByRole('menuitemradio', { name: /Platform/ }));
    await waitFor(() => expect(app.location().href).toBe(secretsPath('platform')));
  });

  it('lands on the first environment, never the one being left', async () => {
    const { app, user, menu } = await openSwitcher(secretsPath('homelab'));
    await user.click(within(menu).getByRole('menuitemradio', { name: /Billing service/ }));
    await waitFor(() => expect(app.location().href).toBe(secretsPath('billing-service')));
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

  it('disables a project the session may not open for want of a second step', async () => {
    const { app, user, menu } = await openSwitcher(secretsPath(), withLockedPlatform());
    const locked = within(menu).getByRole('menuitemradio', { name: /Platform/ });
    expect(locked).toHaveAttribute('aria-disabled', 'true');
    expect(locked).toHaveTextContent('Needs two-step verification');
    expect(locked).not.toHaveTextContent('Developer');
    await user.click(locked);
    expect(app.location().href).toBe(secretsPath());
  });

  it('groups the projects by organization when they span more than one', async () => {
    const projects = threeProjects().map((p) =>
      p.slug === 'billing-service'
        ? { ...p, organization: { id: 'o2', slug: 'zeta', name: 'Zeta Corp' } }
        : p.slug === 'platform'
          ? { ...p, organization: { id: 'o1', slug: 'acme', name: 'Acme' } }
          : p,
    );
    const { menu } = await openSwitcher('/secrets?project=homelab', projects);
    const groups = within(menu).getAllByRole('group');
    // Organizations by name, the instance-level projects last.
    expect(groups.map((g) => g.firstChild?.textContent)).toEqual([
      'Acme',
      'Zeta Corp',
      'No organization',
    ]);
    expect(within(groups[0]).getByRole('menuitemradio', { name: /Platform/ })).toBeInTheDocument();
    expect(within(groups[1]).getByRole('menuitemradio', { name: /Billing/ })).toBeInTheDocument();
    expect(within(groups[2]).getByRole('menuitemradio', { name: /Homelab/ })).toBeInTheDocument();
    expect(groups[0]).toHaveAccessibleName('Acme');
  });

  it('lists the projects ungrouped when they belong to one organization at most', async () => {
    const projects = threeProjects().map((p) =>
      p.slug === 'platform' ? { ...p, organization: { id: 'o1', slug: 'acme', name: 'Acme' } } : p,
    );
    const { menu } = await openSwitcher('/secrets?project=homelab', projects);
    expect(within(menu).queryByRole('group')).not.toBeInTheDocument();
    expect(within(menu).getAllByRole('menuitemradio')).toHaveLength(3);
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

describe('the project picker', () => {
  const picker = () => screen.findByRole('heading', { name: 'Choose a project', level: 1 });
  const choices = () =>
    within(screen.getByRole('list', { name: 'Projects' }))
      .getAllByRole('button')
      .map((b) => b.textContent);

  it('stands in for a page whose address names no project, and comes back to it', async () => {
    const api = fakeApi({ signedIn: true, projects: threeProjects() });
    const app = renderAppInBrowser(api, '/access?tab=groups');
    const heading = await picker();
    expect(heading.closest('section')).toHaveTextContent(
      'This page belongs to a project. Choose one to open it in.',
    );
    // No page underneath asked for anything of a project.
    expect(api.find('GET', '/api/v1/projects/homelab/memberships')).toHaveLength(0);
    const entries = window.history.length;

    await userEvent.setup().click(screen.getByRole('button', { name: /Billing service/ }));
    await waitFor(() => expect(app.location().pathname).toBe('/access'));
    expect(app.location().search).toEqual({ tab: 'groups', project: 'billing-service' });
    expect(new URLSearchParams(window.location.search).get('project')).toBe('billing-service');
    // The picker's address was replaced, so Back never returns to it.
    expect(window.history.length).toBe(entries);
    expect(await screen.findByRole('tab', { name: /Groups/, selected: true })).toBeInTheDocument();
    expect(screen.queryByRole('heading', { name: 'Choose a project' })).not.toBeInTheDocument();
  });

  it('says which project could not be opened, and lists the last one opened first', async () => {
    rememberProject('platform');
    const api = fakeApi({ signedIn: true, projects: threeProjects() });
    const app = renderApp(api, '/project-settings?project=nonesuch');
    const heading = await picker();
    expect(heading.closest('section')).toHaveTextContent(
      'There is no project nonesuch you can open. Choose another to open this page in.',
    );
    expect(choices()[0]).toMatch(/^Platform/);

    await userEvent.setup().click(screen.getByRole('button', { name: /Homelab/ }));
    await waitFor(() => expect(app.location().href).toBe('/project-settings?project=homelab'));
    expect(await screen.findByRole('heading', { name: 'Settings', level: 1 })).toBeInTheDocument();
  });

  it('keeps the folder and the key of a secrets address', async () => {
    const api = fakeApi({ signedIn: true });
    const app = renderApp(api, '/secrets/jellyfin');
    await picker();
    await userEvent.setup().click(screen.getByRole('button', { name: /Homelab/ }));
    await waitFor(() => expect(app.location().href).toBe(secretsPath('homelab', 'jellyfin')));
  });

  it('resumes the project last opened, when that was recently, for an address naming none', async () => {
    rememberProject('billing-service');
    const api = fakeApi({ signedIn: true, projects: threeProjects() });
    const app = renderAppInBrowser(api, '/access?tab=groups');
    await waitFor(() => expect(app.location().pathname).toBe('/access'));
    await waitFor(() =>
      expect(app.location().search).toEqual({ tab: 'groups', project: 'billing-service' }),
    );
    expect(new URLSearchParams(window.location.search).get('project')).toBe('billing-service');
    expect(await screen.findByRole('tab', { name: /Groups/, selected: true })).toBeInTheDocument();
    expect(screen.queryByRole('heading', { name: 'Choose a project' })).not.toBeInTheDocument();
  });

  it('asks again once the project last opened was opened too long ago', async () => {
    const at = Date.now() - resumeWindowMs - 1;
    localStorage.setItem('hearthkey.project', JSON.stringify({ slug: 'platform', at }));
    const api = fakeApi({ signedIn: true, projects: threeProjects() });
    const app = renderApp(api, '/secrets');
    await picker();
    // Still the likeliest choice, so still first.
    expect(choices()[0]).toMatch(/^Platform/);
    await userEvent.setup().click(screen.getByRole('button', { name: /Platform/ }));
    await waitFor(() => expect(app.location().href).toBe(secretsPath('platform')));
    // Choosing it starts the window again.
    expect(lastProject()).toBe('platform');
  });

  it('disables a project the session may not open for want of a second step', async () => {
    const api = fakeApi({ signedIn: true, projects: withLockedPlatform() });
    renderApp(api, '/secrets');
    await picker();
    const locked = screen.getByRole('button', { name: /Platform/ });
    expect(locked).toBeDisabled();
    expect(locked).toHaveTextContent('Needs two-step verification');
    expect(screen.getByRole('button', { name: /Homelab/ })).toBeEnabled();
    expect(screen.getByRole('link', { name: 'Add one to your account' })).toHaveAttribute(
      'href',
      '/account#security',
    );
  });

  it('says nothing of two-step verification when every project opens', async () => {
    renderApp(fakeApi({ signedIn: true, projects: threeProjects() }), '/secrets');
    await picker();
    expect(screen.queryByText(/two-step verification/)).not.toBeInTheDocument();
  });

  it('forgets a remembered project that can no longer be opened', async () => {
    rememberProject('gone');
    renderApp(fakeApi({ signedIn: true }), '/secrets');
    const heading = await picker();
    expect(heading.closest('section')).toHaveTextContent('There is no project gone you can open.');
    expect(lastProject()).toBeNull();
  });

  it('narrows the list by what is typed', async () => {
    renderApp(fakeApi({ signedIn: true, projects: threeProjects() }), '/secrets');
    await picker();
    await userEvent.setup().type(screen.getByRole('searchbox'), 'bill');
    expect(choices()).toHaveLength(1);
    expect(choices()[0]).toMatch(/^Billing service/);
  });
});

const acme = { organizationId: 'o1', organizationSlug: 'acme', organizationName: 'Acme' };

describe("a refusal at the project's organization's door", () => {
  // Every route under one of the organization's projects answers these, so
  // they land on the layout, not on one page; each is fixed by signing in again.
  it('asks for a sign-in with a second step, naming the organization', async () => {
    const api = fakeApi({ signedIn: true });
    api.fails('GET', '/api/v1/projects/homelab', 403, 'mfa_required_by_organization', acme);
    renderApp(api, '/project-settings?project=homelab');

    const heading = await screen.findByRole('heading', {
      name: 'Acme requires two-step verification',
    });
    expect(within(heading).getByText('Acme').closest('bdi')).not.toBeNull();
    expect(screen.getByRole('link', { name: 'Add one' })).toHaveAttribute(
      'href',
      '/account#security',
    );
    // Not the generic screen: retrying the same sign-in would fail the same way.
    expect(screen.queryByRole('button', { name: 'Try again' })).not.toBeInTheDocument();
  });

  it('asks for a new sign-in when the session is older than the organization allows', async () => {
    const api = fakeApi({ signedIn: true });
    api.fails('GET', '/api/v1/projects/homelab', 403, 'organization_session_expired', acme);
    renderApp(api, '/project-settings?project=homelab');
    expect(
      await screen.findByRole('heading', { name: 'Sign in again to work in Acme' }),
    ).toBeInTheDocument();
    expect(screen.queryByRole('link', { name: 'Add one' })).not.toBeInTheDocument();
  });

  it('asks for a newer sign-in when a token is older than the organization allows', async () => {
    const api = fakeApi({ signedIn: true });
    api.fails('GET', '/api/v1/projects/homelab', 403, 'organization_token_expired', acme);
    renderApp(api, '/project-settings?project=homelab');
    expect(
      await screen.findByRole('heading', { name: 'Acme needs a newer sign-in' }),
    ).toBeInTheDocument();
  });

  it('signs out and comes back to the same page after signing in again', async () => {
    const api = fakeApi({ signedIn: true });
    api.fails('GET', '/api/v1/projects/homelab', 403, 'organization_session_expired', acme);
    const app = renderApp(api, '/project-settings?project=homelab');
    await screen.findByRole('heading', { name: 'Sign in again to work in Acme' });
    await userEvent.setup().click(screen.getByRole('button', { name: 'Sign in again' }));

    await waitFor(() => expect(app.location().pathname).toBe('/login'));
    expect(api.find('POST', '/api/v1/auth/logout')).toHaveLength(1);
    expect(app.location().search).toEqual({ redirect: '/project-settings?project=homelab' });
  });

  it('stays signed in, and says so, when signing out fails', async () => {
    const api = fakeApi({ signedIn: true });
    api.fails('GET', '/api/v1/projects/homelab', 403, 'mfa_required_by_organization', acme);
    api.fails('POST', '/api/v1/auth/logout', 503, 'unavailable');
    const app = renderApp(api, '/project-settings?project=homelab');
    await screen.findByRole('heading', { name: 'Acme requires two-step verification' });
    await userEvent.setup().click(screen.getByRole('button', { name: 'Sign in again' }));

    expect(await screen.findByText('Signing out did not work. Try again.')).toBeInTheDocument();
    expect(app.location().pathname).toBe('/project-settings');
  });

  it('still shows the generic screen for any other refusal', async () => {
    const api = fakeApi({ signedIn: true });
    api.fails('GET', '/api/v1/projects/homelab', 403, 'permission_denied');
    renderApp(api, '/project-settings?project=homelab');

    expect(await screen.findByRole('alert')).toHaveTextContent('You are not allowed to do that.');
    expect(screen.queryByRole('button', { name: 'Sign in again' })).not.toBeInTheDocument();
  });
});

describe('the sidebar', () => {
  it('heads the first section Project, never the name, and lists its pages', async () => {
    const api = fakeApi({ signedIn: true, projects: threeProjects() });
    renderApp(api, secretsPath());
    const nav = await screen.findByRole('navigation', { name: 'Sections' });
    expect(within(nav).getByText('Project')).toBeInTheDocument();
    expect(within(nav).queryByText('Homelab')).not.toBeInTheDocument();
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

  it("shows a user an organization owns that organization, and none of the instance's pages", async () => {
    const owned = fakeApi({
      signedIn: true,
      session: { instanceRole: null, organization: { id: 'o1', slug: 'acme', name: 'Acme' } },
    });
    renderApp(owned, secretsPath());
    const nav = await screen.findByRole('navigation', { name: 'Sections' });
    const link = await within(nav).findByRole('link', { name: 'Acme' });
    expect(link).toHaveAttribute('href', '/admin/organizations/acme');
    expect(within(nav).getByText('Administration')).toBeInTheDocument();
    for (const page of ['Users', 'Groups', 'All projects', 'Instance settings']) {
      expect(within(nav).queryByRole('link', { name: page })).not.toBeInTheDocument();
    }
  });

  it('turns a user an organization owns away from an instance administration address', async () => {
    const owned = fakeApi({
      signedIn: true,
      session: { instanceRole: null, organization: { id: 'o1', slug: 'acme', name: 'Acme' } },
    });
    const app = renderApp(owned, '/admin/settings');
    await waitFor(() => expect(app.location().pathname).toBe('/'));
  });

  it('turns a non-admin away from an administration address', async () => {
    const member = fakeApi({ signedIn: true, session: { instanceRole: 'member' } });
    const app = renderApp(member, '/admin/users');
    await waitFor(() => expect(app.location().pathname).toBe('/'));
  });

  it('links to the pages without naming a project, and keeps the one the address names', async () => {
    const api = fakeApi({ signedIn: true, projects: threeProjects() });
    const first = renderApp(api, '/identities');
    let nav = await screen.findByRole('navigation', { name: 'Sections' });
    // Nothing opened yet: a plain heading over plain links, the picker behind them.
    expect(within(nav).getByText('Project')).toBeInTheDocument();
    expect(within(nav).getByRole('link', { name: 'Secrets' })).toHaveAttribute('href', '/secrets');
    const user = userEvent.setup();
    await user.click(within(nav).getByRole('link', { name: 'Secrets' }));
    expect(await screen.findByRole('heading', { name: 'Choose a project' })).toBeInTheDocument();
    first.unmount();

    renderApp(api, secretsPath('billing-service'));
    nav = await screen.findByRole('navigation', { name: 'Sections' });
    await waitFor(() =>
      expect(within(nav).getByRole('link', { name: 'Access Control' })).toHaveAttribute(
        'href',
        '/access?project=billing-service',
      ),
    );
  });

  it('opens the project last opened from a page outside every project', async () => {
    rememberProject('billing-service');
    const api = fakeApi({ signedIn: true, projects: threeProjects() });
    const app = renderApp(api, '/identities');
    const nav = await screen.findByRole('navigation', { name: 'Sections' });
    await userEvent.setup().click(within(nav).getByRole('link', { name: 'Secrets' }));
    await waitFor(() => expect(app.location().href).toBe(secretsPath('billing-service')));
  });

  it('keeps the last project in reach from a page outside every project', async () => {
    const api = fakeApi({ signedIn: true, projects: threeProjects() });
    const first = renderApp(api, secretsPath('billing-service'));
    await screen.findByRole('navigation', { name: 'Sections' });
    first.unmount();

    renderApp(api, '/identities');
    const nav = await screen.findByRole('navigation', { name: 'Sections' });
    // Its permissions decide the links, but the heading never names it.
    await waitFor(() =>
      expect(within(nav).getByRole('link', { name: 'Settings' })).toBeInTheDocument(),
    );
    expect(within(nav).getByText('Project')).toBeInTheDocument();
    expect(within(nav).queryByText('Billing service')).not.toBeInTheDocument();
    // Outside a project there is no project crumb.
    const crumbs = screen.getByRole('navigation', { name: 'breadcrumb' });
    expect(
      within(crumbs).queryByRole('button', { name: 'Billing service' }),
    ).not.toBeInTheDocument();
  });
});
