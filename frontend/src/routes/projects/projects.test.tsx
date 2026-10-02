// @vitest-environment jsdom
import { describe, expect, it } from 'vitest';
import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { defaultProjects, fakeApi, renderApp, secretsPath } from '@/test/harness';
import type { FakeProject } from '@/test/harness';

function withBilling(): FakeProject[] {
  const projects = defaultProjects();
  projects.push({
    id: 'p2',
    name: 'Billing service',
    slug: 'billing-service',
    description: 'Stripe, the ledger database and the invoice renderer.',
    roles: ['admin'],
    environments: [{ id: 'e4', name: 'Production', slug: 'prod' }],
  });
  return projects;
}

describe('the projects list', () => {
  it("shows each project's role, environments and slug", async () => {
    renderApp(fakeApi({ signedIn: true }), '/projects');
    await screen.findByText('Homelab');
    const card = screen.getByText('Homelab').closest('a')!;
    expect(within(card).getByText('homelab')).toBeInTheDocument();
    expect(within(card).getByText('Admin')).toBeInTheDocument();
    expect(within(card).getByText('dev')).toBeInTheDocument();
    expect(within(card).getByText('staging')).toBeInTheDocument();
    expect(within(card).getByText('prod')).toBeInTheDocument();
  });

  it('disables a project the session may not open for want of a second step', async () => {
    const projects = withBilling().map((p) =>
      p.slug === 'billing-service'
        ? {
            ...p,
            organization: { id: 'o1', slug: 'acme', name: 'Acme' },
            mfaRequiredBy: 'organization' as const,
            mfaRequired: true,
          }
        : p,
    );
    renderApp(fakeApi({ signedIn: true, projects }), '/projects');
    await screen.findByText('Billing service');
    const locked = screen.getByText('Billing service').closest('[data-slot="project-card"]')!;
    expect(locked.tagName).not.toBe('A');
    expect(locked).toHaveAttribute('aria-disabled', 'true');
    expect(locked).toHaveTextContent('Needs two-step verification.');
    expect(
      within(locked as HTMLElement).getByRole('link', {
        name: 'Add a second step to your account',
      }),
    ).toHaveAttribute('href', '/account#security');
    expect(screen.getByText('Homelab').closest('a')).toHaveAttribute(
      'href',
      secretsPath('homelab'),
    );
  });

  it('filters by name or slug', async () => {
    renderApp(fakeApi({ signedIn: true, projects: withBilling() }), '/projects');
    await screen.findByText('Homelab');
    const user = userEvent.setup();
    await user.type(screen.getByPlaceholderText('Search projects'), 'billing');
    await waitFor(() => expect(screen.queryByText('Homelab')).not.toBeInTheDocument());
    expect(screen.getByText('Billing service')).toBeInTheDocument();
  });

  it('says so when nothing matches', async () => {
    renderApp(fakeApi({ signedIn: true }), '/projects');
    await screen.findByText('Homelab');
    const user = userEvent.setup();
    await user.type(screen.getByPlaceholderText('Search projects'), 'zzz');
    expect(await screen.findByText('No project matches.')).toBeInTheDocument();
  });

  it('offers New project only to someone who may create one', async () => {
    renderApp(fakeApi({ signedIn: true }), '/projects');
    await screen.findByText('Homelab');
    expect(screen.getByRole('button', { name: 'New project' })).toBeInTheDocument();

    renderApp(fakeApi({ signedIn: true, session: { canCreateProjects: false } }), '/projects');
    await screen.findByText('Homelab');
    expect(screen.queryByRole('button', { name: 'New project' })).not.toBeInTheDocument();
  });

  it('is an empty state offering New project to whoever may create one', async () => {
    renderApp(fakeApi({ signedIn: true, projects: [] }), '/projects');
    await screen.findByText('No projects yet.');
    expect(screen.getByText('Create the first one to start keeping secrets.')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'New project' })).toBeInTheDocument();
  });

  it('tells whoever may not create one to ask an instance admin, with no button', async () => {
    renderApp(
      fakeApi({ signedIn: true, projects: [], session: { canCreateProjects: false } }),
      '/projects',
    );
    await screen.findByText('No projects yet.');
    expect(screen.getByText('Ask an instance admin to create one.')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'New project' })).not.toBeInTheDocument();
  });

  it('opens the dialog itself when the address asks for it', async () => {
    renderApp(fakeApi({ signedIn: true, projects: [] }), '/projects?new=true');
    await screen.findByRole('dialog');
  });
});

describe('the new project dialog', () => {
  async function openDialog(api = fakeApi({ signedIn: true, projects: withBilling() })) {
    const app = renderApp(api, '/projects');
    const user = userEvent.setup();
    await user.click(await screen.findByRole('button', { name: 'New project' }));
    const dialog = await screen.findByRole('dialog');
    return { api, app, user, dialog };
  }

  it('fills the slug from the name until it is edited', async () => {
    const { user, dialog } = await openDialog();
    const name = within(dialog).getByLabelText('Name');
    const slug = within(dialog).getByLabelText('Slug');
    await user.type(name, 'Media library');
    expect(slug).toHaveValue('media-library');
    await user.clear(slug);
    await user.type(slug, 'library');
    await user.type(name, '!');
    expect(slug).toHaveValue('library');
  });

  it('drops what was typed when Cancel is clicked', async () => {
    const { user } = await openDialog();
    let dialog = await screen.findByRole('dialog');
    await user.type(within(dialog).getByLabelText('Name'), 'Media library');
    await user.click(within(dialog).getByRole('button', { name: 'Cancel' }));
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());

    await user.click(screen.getByRole('button', { name: 'New project' }));
    dialog = await screen.findByRole('dialog');
    expect(within(dialog).getByLabelText('Name')).toHaveValue('');
  });

  it('creates a project with the default environments and navigates into it', async () => {
    const { api, app, user, dialog } = await openDialog();
    await user.type(within(dialog).getByLabelText('Name'), 'Media library');
    await user.click(within(dialog).getByRole('button', { name: 'Create project' }));

    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    const [post] = api.find('POST', '/api/v1/projects');
    expect(post.body).toEqual({
      name: 'Media library',
      slug: 'media-library',
      color: expect.any(String),
    });
    await waitFor(() => expect(app.location().href).toBe(secretsPath('media-library')));
  });

  it('starts with a colour chosen, and sends the one picked instead', async () => {
    const { api, user, dialog } = await openDialog();
    const colors = within(dialog).getByRole('radiogroup', { name: 'Color' });
    expect(within(colors).getAllByRole('radio')).toHaveLength(10);
    expect(within(colors).getByRole('radio', { checked: true })).toBeInTheDocument();

    await user.click(within(colors).getByRole('radio', { name: 'Violet' }));
    expect(within(colors).getByRole('radio', { name: 'Violet' })).toBeChecked();
    await user.type(within(dialog).getByLabelText('Name'), 'Media library');
    await user.click(within(dialog).getByRole('button', { name: 'Create project' }));

    await waitFor(() => expect(api.find('POST', '/api/v1/projects')).toHaveLength(1));
    expect(api.find('POST', '/api/v1/projects')[0].body).toMatchObject({ color: 'violet' });
  });

  it('explains a taken slug and keeps the dialog open', async () => {
    const { user, dialog } = await openDialog();
    await user.type(within(dialog).getByLabelText('Name'), 'Homelab');
    await user.click(within(dialog).getByRole('button', { name: 'Create project' }));
    expect(
      await within(dialog).findByText('A project with that slug already exists.'),
    ).toBeInTheDocument();
    expect(screen.getByRole('dialog')).toBeInTheDocument();
  });

  it('tells whoever the server refuses to ask an instance admin', async () => {
    // The button is hidden without canCreateProjects; a request that still
    // reaches the server (say, from a link) is worded specifically anyway.
    const api = fakeApi({ signedIn: true, session: { canCreateProjects: false } });
    renderApp(api, '/projects?new=true');
    const dialog = await screen.findByRole('dialog');
    const user = userEvent.setup();
    await user.type(within(dialog).getByLabelText('Name'), 'Media library');
    await user.click(within(dialog).getByRole('button', { name: 'Create project' }));
    expect(
      await within(dialog).findByText('Ask an instance admin to create a project.'),
    ).toBeInTheDocument();
  });

  it('switches to Custom by itself when a default environment is removed', async () => {
    const { user, dialog } = await openDialog();
    await user.click(within(dialog).getAllByRole('button', { name: /^Remove /gu })[1]);
    expect(within(dialog).getByRole('radio', { name: 'Custom' })).toHaveAttribute(
      'aria-checked',
      'true',
    );
    expect(within(dialog).getByDisplayValue('Development')).toBeInTheDocument();
    expect(within(dialog).getByDisplayValue('Production')).toBeInTheDocument();
    expect(within(dialog).queryByDisplayValue('Staging')).not.toBeInTheDocument();
  });

  it('replaces the list with a project picker under Copy from a project', async () => {
    const { user, dialog } = await openDialog();
    await user.click(within(dialog).getByRole('radio', { name: 'Copy from a project' }));
    expect(within(dialog).queryByText('Development')).not.toBeInTheDocument();
    await user.selectOptions(within(dialog).getByLabelText('Project to copy from'), 'homelab');
    await user.type(within(dialog).getByLabelText('Name'), 'Copy of homelab');
    await user.click(within(dialog).getByRole('button', { name: 'Create project' }));
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
  });
});
