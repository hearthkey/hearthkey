// @vitest-environment jsdom
import { describe, expect, it } from 'vitest';
import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { defaultProjects, fakeApi, renderApp, secretsPath } from '@/test/harness';
import type { FakeApi, FakeProject } from '@/test/harness';

function projectsFixture(): FakeProject[] {
  const [homelab] = defaultProjects();
  return [
    { ...homelab, admins: ['Erik Steinke'] },
    {
      id: 'p2',
      name: 'Billing service',
      slug: 'billing-service',
      description: '',
      roles: ['admin'],
      admins: ['Erik Steinke', 'Priya Raman'],
      environments: [{ id: 'e4', name: 'Development', slug: 'dev' }],
    },
    {
      id: 'p3',
      name: 'Payroll',
      slug: 'payroll',
      description: '',
      roles: [],
      isMember: false,
      admins: ['Priya Raman'],
      environments: [{ id: 'e5', name: 'Development', slug: 'dev' }],
    },
    {
      id: 'p4',
      name: 'Old staging',
      slug: 'old-staging',
      description: '',
      roles: [],
      isMember: false,
      deletedAt: '2026-09-11T10:00:00.000Z',
      environments: [{ id: 'e6', name: 'Development', slug: 'dev' }],
    },
  ];
}

async function openPage(api: FakeApi) {
  const app = renderApp(api, '/admin/projects');
  await screen.findByRole('heading', { name: 'All projects' });
  return app;
}

describe('admin.projects: all projects', () => {
  it('lists every project, including deleted ones, with admins and membership', async () => {
    const api = fakeApi({ signedIn: true, projects: projectsFixture() });
    await openPage(api);
    expect(screen.getByText('Erik Steinke, Priya Raman')).toBeInTheDocument();
    expect(screen.getByText('Not a member')).toBeInTheDocument();
    expect(screen.getByText('Deleted Sep 11')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Join…' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Restore' })).toBeInTheDocument();
    // No organization owns any of them, so there is no column for one.
    expect(screen.queryByRole('columnheader', { name: 'Organization' })).toBeNull();
  });

  it('names the organization that owns each project, and a dash for instance-level ones', async () => {
    const projects = projectsFixture();
    projects[1] = {
      ...projects[1]!,
      organization: { id: 'o1', slug: 'payments', name: 'Payments' },
    };
    const api = fakeApi({ signedIn: true, projects });
    await openPage(api);
    expect(screen.getByRole('columnheader', { name: 'Organization' })).toBeInTheDocument();
    const owned = screen.getByRole('row', { name: /Billing service/ });
    expect(within(owned).getByText('Payments')).toBeInTheDocument();
    const instance = screen.getByRole('row', { name: /Payroll/ });
    expect(within(instance).getByText('–')).toBeInTheDocument();
  });

  it('joining navigates into the project afterwards', async () => {
    const api = fakeApi({ signedIn: true, projects: projectsFixture() });
    const app = await openPage(api);
    const user = userEvent.setup();
    await user.click(screen.getByRole('button', { name: 'Join…' }));
    const dialog = await screen.findByRole('alertdialog');
    expect(within(dialog).getByText(/its other admins will see it/)).toBeInTheDocument();
    await user.click(within(dialog).getByRole('button', { name: 'Join' }));
    await waitFor(() => expect(app.location().href).toBe(secretsPath('payroll')));
    expect(api.find('POST', '/api/v1/projects/p3:join')).toHaveLength(1);
  });

  it('restores a deleted project, optionally under a new slug', async () => {
    const api = fakeApi({ signedIn: true, projects: projectsFixture() });
    await openPage(api);
    const user = userEvent.setup();
    await user.click(screen.getByRole('button', { name: 'Restore' }));
    const dialog = await screen.findByRole('dialog');
    await user.type(within(dialog).getByLabelText(/^New slug/), 'staging-2');
    await user.click(within(dialog).getByRole('button', { name: 'Restore' }));
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    const [post] = api.find('POST', '/api/v1/projects/p4:restore');
    expect(post.body).toEqual({ slug: 'staging-2' });
  });
});

describe('admin.projects: who can create projects', () => {
  it('shows the fixed instance-admins row, groups and expired entries', async () => {
    const api = fakeApi({
      signedIn: true,
      groups: [{ id: 'g1', slug: 'platform', name: 'Platform', memberCount: 5 }],
      access: { people: [{ id: 'u2', name: 'Dana Okafor', email: 'dana@example.com' }] },
      instancePrivileges: [
        { id: 'priv-1', subject: { type: 'group', id: 'g1' } },
        {
          id: 'priv-2',
          subject: { type: 'user', id: 'u2' },
          temporaryAccessEndTime: '2026-09-10T00:00:00.000Z',
          expired: true,
        },
      ],
    });
    await openPage(api);
    expect(screen.getByText('Instance admins')).toBeInTheDocument();
    expect(screen.getByText('Always')).toBeInTheDocument();
    expect(screen.getByText('5 members')).toBeInTheDocument();
    expect(screen.getByText('Dana Okafor').parentElement).toHaveClass('line-through');
    expect(screen.getByText('Expired')).toBeInTheDocument();
    // The fixed row has no Remove button; the two grants do.
    expect(screen.getAllByRole('button', { name: 'Remove' })).toHaveLength(2);
  });

  it('adds a person and posts the project: create document', async () => {
    const api = fakeApi({
      signedIn: true,
      access: { people: [{ id: 'u2', name: 'Dana Okafor', email: 'dana@example.com' }] },
    });
    await openPage(api);
    const user = userEvent.setup();
    await user.click(screen.getByRole('button', { name: 'Add…' }));
    const dialog = await screen.findByRole('dialog');
    await user.type(within(dialog).getByLabelText('Search by name or email'), 'dana');
    await user.click(await within(dialog).findByText('Dana Okafor'));
    await user.click(within(dialog).getByRole('button', { name: 'Add' }));
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    const [post] = api.find('POST', '/api/v1/instance/privileges');
    expect(post.body).toEqual({
      subject: { type: 'user', id: 'u2' },
      permissions: [{ subject: 'project', action: ['create'] }],
    });
  });

  it('grants identity and organization creation too, and lists what each grant allows', async () => {
    const api = fakeApi({
      signedIn: true,
      access: { people: [{ id: 'u2', name: 'Dana Okafor', email: 'dana@example.com' }] },
    });
    await openPage(api);
    const user = userEvent.setup();
    await user.click(screen.getByRole('button', { name: 'Add…' }));
    const dialog = await screen.findByRole('dialog');
    await user.type(within(dialog).getByLabelText('Search by name or email'), 'dana');
    await user.click(await within(dialog).findByText('Dana Okafor'));
    const grants = within(dialog).getByRole('group', { name: 'May create' });
    await user.click(within(grants).getByRole('checkbox', { name: 'Projects' }));
    // With nothing to grant there is nothing to add.
    expect(within(dialog).getByRole('button', { name: 'Add' })).toBeDisabled();
    await user.click(within(grants).getByRole('checkbox', { name: 'Machine identities' }));
    await user.click(within(grants).getByRole('checkbox', { name: 'Organizations' }));
    await user.click(within(dialog).getByRole('button', { name: 'Add' }));
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());

    const [post] = api.find('POST', '/api/v1/instance/privileges');
    expect(post.body).toEqual({
      subject: { type: 'user', id: 'u2' },
      permissions: [
        { subject: 'identity', action: ['create'] },
        { subject: 'organization', action: ['create'] },
      ],
    });
    const row = (await screen.findByText('Dana Okafor')).closest('tr')!;
    expect(within(row).getByText('Machine identities')).toBeInTheDocument();
    expect(within(row).getByText('Organizations')).toBeInTheDocument();
    expect(within(row).queryByText('Projects')).not.toBeInTheDocument();
  });

  it('grants a duration when one is chosen', async () => {
    const api = fakeApi({
      signedIn: true,
      access: { people: [{ id: 'u2', name: 'Dana Okafor', email: 'dana@example.com' }] },
    });
    await openPage(api);
    const user = userEvent.setup();
    await user.click(screen.getByRole('button', { name: 'Add…' }));
    const dialog = await screen.findByRole('dialog');
    await user.type(within(dialog).getByLabelText('Search by name or email'), 'dana');
    await user.click(await within(dialog).findByText('Dana Okafor'));
    const duration = within(dialog).getByRole('radiogroup', { name: 'Access' });
    await user.click(within(duration).getByRole('radio', { name: '7 days' }));
    await user.click(within(dialog).getByRole('button', { name: 'Add' }));
    await waitFor(() => expect(api.find('POST', '/api/v1/instance/privileges')).toHaveLength(1));
    const [post] = api.find('POST', '/api/v1/instance/privileges');
    expect(post.body).toMatchObject({ temporaryRange: '7d' });
  });

  it('picks a group instead of a person', async () => {
    const api = fakeApi({
      signedIn: true,
      groups: [{ id: 'g1', slug: 'platform', name: 'Platform', memberCount: 5 }],
    });
    await openPage(api);
    const user = userEvent.setup();
    await user.click(screen.getByRole('button', { name: 'Add…' }));
    const dialog = await screen.findByRole('dialog');
    await user.click(within(dialog).getByRole('button', { name: 'Group' }));
    await user.click(await within(dialog).findByText('Platform'));
    await user.click(within(dialog).getByRole('button', { name: 'Add' }));
    const [post] = await waitFor(() => {
      const calls = api.find('POST', '/api/v1/instance/privileges');
      expect(calls).toHaveLength(1);
      return calls;
    });
    expect(post.body).toEqual({
      subject: { type: 'group', id: 'g1' },
      permissions: [{ subject: 'project', action: ['create'] }],
    });
  });

  it('removes a grant behind a confirmation', async () => {
    const api = fakeApi({
      signedIn: true,
      groups: [{ id: 'g1', slug: 'platform', name: 'Platform', memberCount: 5 }],
      instancePrivileges: [{ id: 'priv-1', subject: { type: 'group', id: 'g1' } }],
    });
    await openPage(api);
    const user = userEvent.setup();
    await user.click(screen.getByRole('button', { name: 'Remove' }));
    const confirm = await screen.findByRole('alertdialog');
    await user.click(within(confirm).getByRole('button', { name: 'Remove' }));
    await waitFor(() =>
      expect(api.find('DELETE', '/api/v1/instance/privileges/priv-1')).toHaveLength(1),
    );
    await waitFor(() => expect(screen.queryByText('Platform')).not.toBeInTheDocument());
  });
});
