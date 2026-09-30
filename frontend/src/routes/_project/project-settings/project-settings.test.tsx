// @vitest-environment jsdom
import { describe, expect, it } from 'vitest';
import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { defaultProjects, fakeApi, renderApp } from '@/test/harness';
import type { FakeApi, FakeProject } from '@/test/harness';

const settingsPath = (project = 'homelab') => `/project-settings?project=${project}`;

function openPage(api: FakeApi, project = 'homelab') {
  return renderApp(api, settingsPath(project));
}

/** The environments table, scoped so its row text never collides with the
 * dev-only tools panel, which shares the word "Development" with a row. */
async function environmentsTable() {
  return within(await screen.findByRole('table'));
}

describe('project settings: general', () => {
  it('saves changed fields and shows a confirmation', async () => {
    const api = fakeApi({ signedIn: true });
    openPage(api);
    const user = userEvent.setup();
    const name = await screen.findByLabelText('Name');
    await user.clear(name);
    await user.type(name, 'The Homelab');
    await user.click(screen.getByRole('button', { name: 'Save' }));

    await screen.findByText('Saved');
    const [patch] = api.find('PATCH', '/api/v1/projects/homelab');
    expect(patch.body).toEqual({ name: 'The Homelab' });
  });

  it('saves a picked colour on its own', async () => {
    const api = fakeApi({ signedIn: true });
    openPage(api);
    const user = userEvent.setup();
    const colors = await screen.findByRole('radiogroup', { name: 'Color' });
    expect(within(colors).getByRole('radio', { name: 'Teal' })).toBeChecked();
    await user.click(within(colors).getByRole('radio', { name: 'Violet' }));
    await user.click(screen.getByRole('button', { name: 'Save' }));

    await screen.findByText('Saved');
    const [patch] = api.find('PATCH', '/api/v1/projects/homelab');
    expect(patch.body).toEqual({ color: 'violet' });
    await waitFor(() =>
      expect(within(colors).getByRole('radio', { name: 'Violet' })).toBeChecked(),
    );
  });

  it('follows a changed slug to the new address', async () => {
    const api = fakeApi({ signedIn: true });
    const app = openPage(api);
    const user = userEvent.setup();
    const slug = await screen.findByLabelText('Slug');
    await user.clear(slug);
    await user.type(slug, 'the-homelab');
    await user.click(screen.getByRole('button', { name: 'Save' }));
    await waitFor(() => expect(app.location().href).toBe('/project-settings?project=the-homelab'));
  });

  it('sends nothing, and shows no confirmation, when nothing changed', async () => {
    const api = fakeApi({ signedIn: true });
    openPage(api);
    const user = userEvent.setup();
    await screen.findByLabelText('Name');
    await user.click(screen.getByRole('button', { name: 'Save' }));
    expect(api.find('PATCH', '/api/v1/projects/homelab')).toHaveLength(0);
    expect(screen.queryByText('Saved')).not.toBeInTheDocument();
  });
});

describe('project settings: environments', () => {
  it('reorders with the keyboard in one request', async () => {
    const api = fakeApi({ signedIn: true });
    openPage(api);
    const table = await environmentsTable();
    const user = userEvent.setup();
    await table.findByText('Staging');
    await user.click(table.getAllByRole('button', { name: 'Move down' })[0]);

    const [patch] = api.find('PATCH', '/api/v1/projects/homelab/environments/dev');
    expect(patch.body).toEqual({ position: 1 });
    await waitFor(() =>
      expect(api.projects[0].environments.map((e) => e.slug)).toEqual(['staging', 'dev', 'prod']),
    );
    expect(api.find('PATCH', '/api/v1/projects/homelab/environments/dev')).toHaveLength(1);
  });

  it('disables moving the first row up and the last row down', async () => {
    openPage(fakeApi({ signedIn: true }));
    const table = await environmentsTable();
    await table.findByText('Staging');
    const ups = table.getAllByRole('button', { name: 'Move up' });
    const downs = table.getAllByRole('button', { name: 'Move down' });
    expect(ups[0]).toBeDisabled();
    expect(downs[downs.length - 1]).toBeDisabled();
  });

  it('drops what was typed in Add when Cancel is clicked', async () => {
    openPage(fakeApi({ signedIn: true }));
    const user = userEvent.setup();
    await user.click(await screen.findByRole('button', { name: 'Add' }));
    let dialog = await screen.findByRole('dialog');
    await user.type(within(dialog).getByLabelText('Name'), 'QA');
    await user.click(within(dialog).getByRole('button', { name: 'Cancel' }));
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());

    await user.click(screen.getByRole('button', { name: 'Add' }));
    dialog = await screen.findByRole('dialog');
    expect(within(dialog).getByLabelText('Name')).toHaveValue('');
  });

  it('adds an environment', async () => {
    const api = fakeApi({ signedIn: true });
    openPage(api);
    const user = userEvent.setup();
    await user.click(await screen.findByRole('button', { name: 'Add' }));
    const dialog = await screen.findByRole('dialog');
    await user.type(within(dialog).getByLabelText('Name'), 'QA');
    await user.type(within(dialog).getByLabelText('Slug'), 'qa');
    await user.click(within(dialog).getByRole('button', { name: 'Add' }));

    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    const table = await environmentsTable();
    await table.findByText('QA');
    const [post] = api.find('POST', '/api/v1/projects/homelab/environments');
    expect(post.body).toEqual({ name: 'QA', slug: 'qa' });
  });

  it('renames an environment', async () => {
    const api = fakeApi({ signedIn: true });
    openPage(api);
    const user = userEvent.setup();
    const table = await environmentsTable();
    const row = (await table.findByText('Staging')).closest('tr')!;
    await user.click(within(row).getByRole('button', { name: 'Edit' }));
    const dialog = await screen.findByRole('dialog');
    const name = within(dialog).getByLabelText('Name');
    await user.clear(name);
    await user.type(name, 'Staged');
    await user.click(within(dialog).getByRole('button', { name: 'Save' }));

    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    const [patch] = api.find('PATCH', '/api/v1/projects/homelab/environments/staging');
    expect(patch.body).toEqual({ name: 'Staged' });
  });

  it('offers to rewrite the roles and privileges that name a changed slug', async () => {
    const projects = defaultProjects();
    projects[0].environments[0].refs = { roles: 2, privileges: 1 };
    const api = fakeApi({ signedIn: true, projects });
    openPage(api);
    const user = userEvent.setup();
    const table = await environmentsTable();
    const row = (await table.findByText('Staging')).closest('tr')!;
    const devRow = row.previousElementSibling as HTMLElement;
    await user.click(within(devRow).getByRole('button', { name: 'Edit' }));
    const dialog = await screen.findByRole('dialog');
    const slug = within(dialog).getByLabelText('Slug');
    await user.clear(slug);
    await user.type(slug, 'development');
    await user.click(within(dialog).getByRole('button', { name: 'Save' }));

    const confirm = await screen.findByRole('alertdialog');
    expect(
      within(confirm).getByText('2 roles and 1 privileges name the old slug directly.', {
        exact: false,
      }),
    ).toBeInTheDocument();
    await user.click(within(confirm).getByRole('button', { name: 'Save and update' }));

    await waitFor(() => expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument());
    const patches = api.find('PATCH', '/api/v1/projects/homelab/environments/dev');
    expect(patches.at(-1)?.body).toEqual({ slug: 'development', rewriteRules: true });
  });

  it('deletes an environment only once its slug is typed exactly', async () => {
    const api = fakeApi({ signedIn: true });
    openPage(api);
    const user = userEvent.setup();
    const table = await environmentsTable();
    const row = (await table.findByText('Staging')).closest('tr')!;
    await user.click(within(row).getByRole('button', { name: 'Delete' }));
    const confirm = await screen.findByRole('alertdialog');
    const button = within(confirm).getByRole('button', { name: 'Delete' });
    expect(button).toBeDisabled();
    await user.type(within(confirm).getByRole('textbox'), 'staging');
    expect(button).toBeEnabled();
    await user.click(button);

    await waitFor(() => expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument());
    expect(api.find('DELETE', '/api/v1/projects/homelab/environments/staging')).toHaveLength(1);
    expect(table.queryByText('Staging')).not.toBeInTheDocument();
  });

  it('leaves out reordering and editing without environments: edit', async () => {
    const projects = defaultProjects();
    projects[0].permissions = [
      { subject: 'project', action: ['edit', 'delete'] },
      { subject: 'environments', action: ['read'] },
    ];
    openPage(fakeApi({ signedIn: true, projects }));
    const table = await environmentsTable();
    await table.findByText('Staging');
    expect(table.queryByRole('button', { name: 'Move up' })).not.toBeInTheDocument();
    expect(table.queryByRole('button', { name: 'Edit' })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Add' })).not.toBeInTheDocument();
  });
});

describe('project settings: adding secrets', () => {
  it('saves the default environments and the overwrite choice as each changes', async () => {
    const api = fakeApi({ signedIn: true });
    openPage(api);
    const user = userEvent.setup();
    const picker = await screen.findByRole('combobox', { name: 'Start new secrets in' });
    expect(screen.getByRole('radio', { name: /Ask first/ })).toBeChecked();

    await user.click(picker);
    await user.click(await screen.findByRole('option', { name: 'Production' }));
    await waitFor(() => expect(api.find('PATCH', '/api/v1/projects/homelab')).toHaveLength(1));
    expect(api.find('PATCH', '/api/v1/projects/homelab')[0].body).toEqual({
      defaultEnvironments: ['prod'],
    });
    await user.keyboard('{Escape}');

    const overwrite = screen.getByRole('radiogroup', { name: 'When the key is already there' });
    await user.click(within(overwrite).getByRole('radio', { name: /Refuse/ }));
    await waitFor(() => expect(api.find('PATCH', '/api/v1/projects/homelab')).toHaveLength(2));
    expect(api.find('PATCH', '/api/v1/projects/homelab')[1].body).toEqual({
      secretOverwrite: 'error',
    });
    await waitFor(() => expect(screen.getByRole('radio', { name: /Refuse/ })).toBeChecked());
    expect(api.projects[0].defaultEnvironments).toEqual(['prod']);
    expect(api.projects[0].secretOverwrite).toBe('error');
  });
});

describe('project settings: security', () => {
  it('is absent until the server returns enforceMfa', async () => {
    openPage(fakeApi({ signedIn: true }));
    await (await environmentsTable()).findByText('Staging');
    expect(screen.queryByText('Require two-step verification')).not.toBeInTheDocument();
  });

  it('toggles enforceMfa once the server carries the field', async () => {
    const projects = defaultProjects();
    projects[0].enforceMfa = false;
    const api = fakeApi({ signedIn: true, projects });
    openPage(api);
    const user = userEvent.setup();
    const toggle = await screen.findByRole('switch', { name: 'Require two-step verification' });
    expect(toggle).toHaveAttribute('aria-checked', 'false');
    await user.click(toggle);

    await waitFor(() => expect(toggle).toHaveAttribute('aria-checked', 'true'));
    const [patch] = api.find('PATCH', '/api/v1/projects/homelab');
    expect(patch.body).toEqual({ enforceMfa: true });
  });

  it('shows why turning it on was refused, and leaves the switch off', async () => {
    const projects = defaultProjects();
    projects[0].enforceMfa = false;
    const api = fakeApi({ signedIn: true, projects });
    api.fails('PATCH', '/api/v1/projects/homelab', 403, 'mfa_required_for_project');
    openPage(api);
    const user = userEvent.setup();
    const toggle = await screen.findByRole('switch', { name: 'Require two-step verification' });
    await user.click(toggle);

    await screen.findByText(
      'This project requires two-step verification, and you signed in with a password only.',
    );
    expect(
      screen.getByText('Sign in again if you already have a second step, or', { exact: false }),
    ).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'set one up on your account' })).toHaveAttribute(
      'href',
      '/account#security',
    );
    expect(toggle).toHaveAttribute('aria-checked', 'false');
    expect(api.find('PATCH', '/api/v1/projects/homelab')).toHaveLength(1);
  });
});

describe('project settings: danger zone', () => {
  it('disables Leave and names the group for group-only access', async () => {
    const projects = defaultProjects();
    projects[0].viaGroups = ['platform'];
    openPage(fakeApi({ signedIn: true, projects }));
    await (await environmentsTable()).findByText('Staging');
    expect(screen.getByText('platform', { exact: false })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Leave' })).toBeDisabled();
  });

  it('leaves the project and returns to the list', async () => {
    const api = fakeApi({ signedIn: true });
    const app = openPage(api);
    const user = userEvent.setup();
    await user.click(await screen.findByRole('button', { name: 'Leave' }));
    const confirm = await screen.findByRole('alertdialog');
    await user.click(within(confirm).getByRole('button', { name: 'Leave' }));

    await waitFor(() => expect(app.location().pathname).toBe('/projects'));
    expect(api.find('POST', '/api/v1/projects/homelab:leave')).toHaveLength(1);
  });

  it('deletes the project only once its slug is typed exactly', async () => {
    const api = fakeApi({ signedIn: true });
    const app = openPage(api);
    const user = userEvent.setup();
    await user.click(await screen.findByRole('button', { name: 'Delete…' }));
    const confirm = await screen.findByRole('alertdialog');
    const button = within(confirm).getByRole('button', { name: 'Delete' });
    expect(button).toBeDisabled();
    await user.type(within(confirm).getByRole('textbox'), 'homelab');
    expect(button).toBeEnabled();
    await user.click(button);

    await waitFor(() => expect(app.location().pathname).toBe('/projects'));
    expect(
      api.find('DELETE', '/api/v1/projects/homelab').filter((c) => c.query.get('confirm')),
    ).toHaveLength(1);
  });

  it('hides Delete without project: delete', async () => {
    const projects: FakeProject[] = defaultProjects();
    projects[0].permissions = [
      { subject: 'project', action: ['edit'] },
      { subject: 'environments', action: ['read'] },
    ];
    openPage(fakeApi({ signedIn: true, projects }));
    await (await environmentsTable()).findByText('Staging');
    expect(screen.queryByRole('button', { name: 'Delete…' })).not.toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Leave' })).toBeInTheDocument();
  });
});
