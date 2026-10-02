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
    await user.click(screen.getByRole('button', { name: 'Save changes' }));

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
    await user.click(screen.getByRole('button', { name: 'Save changes' }));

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
    await user.click(screen.getByRole('button', { name: 'Save changes' }));
    await waitFor(() => expect(app.location().href).toBe('/project-settings?project=the-homelab'));
  });

  it('offers Save and Discard only once something changed', async () => {
    const api = fakeApi({ signedIn: true });
    openPage(api);
    const user = userEvent.setup();
    const name = await screen.findByLabelText('Name');
    const save = screen.getByRole('button', { name: 'Save changes' });
    const discard = screen.getByRole('button', { name: 'Discard' });
    expect(save).toBeDisabled();
    expect(discard).toBeDisabled();

    await user.type(name, '!');
    expect(save).toBeEnabled();
    await user.click(discard);
    expect(name).toHaveValue('Homelab');
    expect(save).toBeDisabled();
    expect(api.find('PATCH', '/api/v1/projects/homelab')).toHaveLength(0);
  });
});

describe('project settings: leaving', () => {
  it('asks before leaving with unsaved changes, and stays on Cancel', async () => {
    const api = fakeApi({ signedIn: true });
    const app = openPage(api);
    const user = userEvent.setup();
    await user.type(await screen.findByLabelText('Name'), '!');
    await user.click(screen.getByRole('link', { name: 'Identities' }));

    const confirm = await screen.findByRole('alertdialog', { name: 'Leave without saving?' });
    await user.click(within(confirm).getByRole('button', { name: 'Cancel' }));
    await waitFor(() => expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument());
    expect(app.location().pathname).toBe('/project-settings');
    expect(screen.getByLabelText('Name')).toHaveValue('Homelab!');
  });

  it('leaves without saving once confirmed', async () => {
    const api = fakeApi({ signedIn: true });
    const app = openPage(api);
    const user = userEvent.setup();
    await user.type(await screen.findByLabelText('Name'), '!');
    await user.click(screen.getByRole('link', { name: 'Identities' }));

    const confirm = await screen.findByRole('alertdialog');
    await user.click(within(confirm).getByRole('button', { name: 'Leave' }));
    await waitFor(() => expect(app.location().pathname).toBe('/identities'));
    expect(api.find('PATCH', '/api/v1/projects/homelab')).toHaveLength(0);
  });

  it('leaves without asking when nothing changed or once saved', async () => {
    const api = fakeApi({ signedIn: true });
    const app = openPage(api);
    const user = userEvent.setup();
    await user.type(await screen.findByLabelText('Name'), '!');
    await user.click(screen.getByRole('button', { name: 'Save changes' }));
    await screen.findByText('Saved');
    await user.click(screen.getByRole('link', { name: 'Identities' }));
    await waitFor(() => expect(app.location().pathname).toBe('/identities'));
    expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument();
  });

  it('follows a renamed slug without asking', async () => {
    const api = fakeApi({ signedIn: true });
    const app = openPage(api);
    const user = userEvent.setup();
    const slug = await screen.findByLabelText('Slug');
    await user.clear(slug);
    await user.type(slug, 'the-homelab');
    await user.click(screen.getByRole('button', { name: 'Save changes' }));
    await waitFor(() => expect(app.location().href).toBe('/project-settings?project=the-homelab'));
    expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Save changes' })).toBeDisabled();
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

  it("says the organization's own rules hold a slug, without offering a rewrite the server would refuse", async () => {
    const projects = defaultProjects();
    projects[0].environments[0].refs = { roles: 0, privileges: 0, guardrails: 1 };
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

    expect(
      await within(dialog).findByText(/0 roles, 0 privileges and 1 guardrails/),
    ).toBeInTheDocument();
    expect(screen.queryByRole('alertdialog')).toBeNull();
    expect(api.find('PATCH', '/api/v1/projects/homelab/environments/dev')).toHaveLength(1);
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
  it('saves the default environments and the overwrite choice with the page', async () => {
    const api = fakeApi({ signedIn: true });
    openPage(api);
    const user = userEvent.setup();
    const picker = await screen.findByRole('combobox', { name: 'Start new secrets in' });
    expect(screen.getByRole('radio', { name: /Ask first/ })).toBeChecked();

    await user.click(picker);
    await user.click(await screen.findByRole('option', { name: 'Production' }));
    await user.keyboard('{Escape}');
    const overwrite = screen.getByRole('radiogroup', { name: 'When the key is already there' });
    await user.click(within(overwrite).getByRole('radio', { name: /Refuse/ }));
    expect(api.find('PATCH', '/api/v1/projects/homelab')).toHaveLength(0);

    await user.click(screen.getByRole('button', { name: 'Save changes' }));
    await screen.findByText('Saved');
    expect(api.find('PATCH', '/api/v1/projects/homelab')).toHaveLength(1);
    expect(api.find('PATCH', '/api/v1/projects/homelab')[0].body).toEqual({
      defaultEnvironments: ['prod'],
      secretOverwrite: 'error',
    });
    expect(screen.getByRole('radio', { name: /Refuse/ })).toBeChecked();
    expect(api.projects[0].defaultEnvironments).toEqual(['prod']);
    expect(api.projects[0].secretOverwrite).toBe('error');
  });
});

describe('project settings: security', () => {
  // A project no longer requires two-step verification of anyone: the card
  // only says which level does, and offers nothing to change.
  it('has no switch, and says when nothing requires a second step here', async () => {
    const api = fakeApi({ signedIn: true });
    openPage(api);
    expect(await screen.findByText('Not required of you here.')).toBeInTheDocument();
    expect(screen.queryByRole('switch')).not.toBeInTheDocument();
    expect(
      screen.getByText(
        "The instance and the project's organization decide this; a project does not.",
      ),
    ).toBeInTheDocument();
  });

  it('names the instance when it is the level that requires it', async () => {
    const projects = defaultProjects();
    projects[0].mfaRequiredBy = 'instance';
    openPage(fakeApi({ signedIn: true, projects }));
    expect(await screen.findByText('Required of you here by this instance.')).toBeInTheDocument();
  });

  it('names the organization, isolated, when it is the level that requires it', async () => {
    const projects = defaultProjects();
    projects[0].organization = { id: 'o1', slug: 'acme', name: 'Acme' };
    projects[0].mfaRequiredBy = 'organization';
    openPage(fakeApi({ signedIn: true, projects }));
    const line = await screen.findByText(/which owns this project/);
    expect(line).toHaveTextContent('Required of you here by Acme, which owns this project.');
    expect(within(line).getByText('Acme').closest('bdi')).not.toBeNull();
  });
});

const acme = { id: 'o1', slug: 'acme', name: 'Acme' };
const globex = { id: 'o2', slug: 'globex', name: 'Globex' };

/** One organization standing, as `/auth/me` lists it. */
const standing = (
  org: typeof acme,
  over: { admin?: boolean; canCreateProjects?: boolean } = {},
) => ({
  ...org,
  roles: over.admin ? ['admin'] : ['member'],
  viaGroups: [],
  owner: false,
  canCreateProjects: over.canCreateProjects ?? false,
  canCreateIdentities: false,
});

function inAcme() {
  const projects = defaultProjects();
  projects[0].organization = acme;
  return projects;
}

async function chooseOrganization(user: ReturnType<typeof userEvent.setup>, name: string) {
  await user.click(await screen.findByRole('combobox', { name: 'Owned by' }));
  await user.click(await screen.findByRole('option', { name }));
}

describe('project settings: organization', () => {
  it('only reads for someone who may not move it', async () => {
    openPage(fakeApi({ signedIn: true, projects: inAcme() }));
    const card = (await screen.findByRole('heading', { name: 'Organization' })).parentElement!;
    expect(await within(card).findByText('Acme')).toBeInTheDocument();
    expect(within(card).queryByRole('combobox')).not.toBeInTheDocument();
  });

  it('only reads for an admin the organization owns, who could not follow the project out', async () => {
    openPage(
      fakeApi({
        signedIn: true,
        projects: inAcme(),
        session: {
          instanceRole: null,
          organization: acme,
          organizations: [{ ...standing(acme, { admin: true }), owner: true }],
        },
      }),
    );
    const card = (await screen.findByRole('heading', { name: 'Organization' })).parentElement!;
    expect(await within(card).findByText('Acme')).toBeInTheDocument();
    expect(within(card).queryByRole('combobox')).not.toBeInTheDocument();
  });

  it('says an instance-level project has no organization', async () => {
    openPage(fakeApi({ signedIn: true }));
    const card = (await screen.findByRole('heading', { name: 'Organization' })).parentElement!;
    expect(within(card).getByText('No organization (instance-level)')).toBeInTheDocument();
    expect(within(card).queryByRole('combobox')).not.toBeInTheDocument();
  });

  it('moves an instance-level project into an organization the caller may create projects in', async () => {
    const api = fakeApi({
      signedIn: true,
      session: {
        organizations: [standing(acme, { canCreateProjects: true }), standing(globex)],
      },
    });
    openPage(api);
    const user = userEvent.setup();
    await user.click(await screen.findByRole('combobox', { name: 'Owned by' }));
    // Globex lets the caller create nothing, so the project cannot go there.
    expect(screen.queryByRole('option', { name: 'Globex' })).not.toBeInTheDocument();
    await user.click(await screen.findByRole('option', { name: 'Acme' }));

    const dialog = await screen.findByRole('alertdialog');
    expect(dialog).toHaveAccessibleName('Move Homelab into Acme?');
    await user.click(within(dialog).getByRole('button', { name: 'Move' }));
    await waitFor(() => expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument());

    expect(api.find('PATCH', '/api/v1/projects/homelab').map((c) => c.body)).toEqual([
      { organizationId: 'o1' },
    ]);
    expect(api.projects[0].organization).toEqual(acme);
    // Not part of the page's form: nothing is left to save.
    expect(screen.getByRole('button', { name: 'Save changes' })).toBeDisabled();
  });

  it('removes the members the organization owns before moving out, and keeps the rest', async () => {
    const api = fakeApi({
      signedIn: true,
      projects: inAcme(),
      session: { organizations: [standing(acme, { admin: true })] },
      access: {
        people: [
          { id: 'u-owned', name: 'Olive Owned', email: 'olive@acme.test' },
          { id: 'u-ext', name: 'Ezra External', email: 'ezra@example.com' },
          { id: 'u-inh', name: 'Ines Inherited', email: 'ines@acme.test' },
        ],
        memberships: [
          { id: 'mb-owned', type: 'user', subjectId: 'u-owned', roles: [{ role: 'member' }] },
          {
            id: 'mb-ext',
            type: 'user',
            subjectId: 'u-ext',
            roles: [{ role: 'admin' }],
            external: true,
          },
          {
            id: 'mb-inh',
            type: 'user',
            subjectId: 'u-inh',
            roles: [{ role: 'viewer' }],
            inheritedFrom: acme,
          },
        ],
      },
    });
    openPage(api);
    const user = userEvent.setup();
    await chooseOrganization(user, 'No organization (instance-level)');

    const dialog = await screen.findByRole('alertdialog');
    expect(dialog).toHaveAccessibleName('Move Homelab out of Acme?');
    const removed = await within(dialog).findByRole('list', {
      name: 'Members that moving removes',
    });
    const rows = within(removed).getAllByRole('listitem');
    expect(rows).toHaveLength(1);
    expect(rows[0]).toHaveTextContent('Olive Owned');
    await user.click(within(dialog).getByRole('button', { name: 'Remove 1 member and move' }));
    await waitFor(() => expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument());

    expect(api.find('DELETE', '/api/v1/projects/homelab/memberships/mb-owned')).toHaveLength(1);
    expect(api.find('PATCH', '/api/v1/projects/homelab').map((c) => c.body)).toEqual([
      { organizationId: null },
    ]);
    expect(api.projects[0].organization).toBeNull();
    expect(api.access.memberships.map((mb) => mb.id)).toEqual(['mb-ext']);
  });

  it('moves between organizations in two steps, out and then in', async () => {
    const api = fakeApi({
      signedIn: true,
      projects: inAcme(),
      session: {
        organizations: [
          standing(acme, { admin: true }),
          standing(globex, { canCreateProjects: true }),
        ],
      },
    });
    openPage(api);
    const user = userEvent.setup();
    await chooseOrganization(user, 'Globex');

    const dialog = await screen.findByRole('alertdialog');
    expect(dialog).toHaveAccessibleName('Move Homelab from Acme to Globex?');
    await user.click(within(dialog).getByRole('button', { name: 'Move' }));
    await waitFor(() => expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument());
    expect(api.find('PATCH', '/api/v1/projects/homelab').map((c) => c.body)).toEqual([
      { organizationId: null },
      { organizationId: 'o2' },
    ]);
    expect(api.projects[0].organization).toEqual(globex);
  });

  it("shows the server's refusal and keeps the dialog open", async () => {
    const api = fakeApi({
      signedIn: true,
      session: { organizations: [standing(acme, { canCreateProjects: true })] },
    });
    api.fails('PATCH', '/api/v1/projects/homelab', 409, 'external_members_not_allowed', {
      organizationId: 'o1',
      organizationSlug: 'acme',
      organizationName: 'Acme',
    });
    openPage(api);
    const user = userEvent.setup();
    await chooseOrganization(user, 'Acme');
    const dialog = await screen.findByRole('alertdialog');
    await user.click(within(dialog).getByRole('button', { name: 'Move' }));
    expect(
      await within(dialog).findByText('Acme does not allow members from outside it.'),
    ).toBeInTheDocument();
    expect(api.projects[0].organization ?? null).toBeNull();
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
