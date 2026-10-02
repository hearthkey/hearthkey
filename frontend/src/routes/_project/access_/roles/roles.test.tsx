// @vitest-environment jsdom
// The Roles tab of the access page and the role editor, through the real router.
import { afterAll, afterEach, beforeAll, describe, expect, it, vi } from 'vitest';
import { configure, fireEvent, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { overwriteGetLocale } from '@/paraglide/runtime';
import type { Rule } from '@/lib/api';
import {
  addressParams,
  builtInRoles,
  defaultProjects,
  fakeApi,
  historyGo,
  renderApp,
  renderAppInBrowser,
  secretsPath,
} from '@/test/harness';
import type { FakeApiOptions, FakeRole } from '@/test/harness';
import en from '../../../../../messages/en.json';

// The editor puts several Base UI popups on screen per rule, which jsdom is
// slow to mount: one second is not enough for a page to settle here.
configure({ asyncUtilTimeout: 5000 });
vi.setConfig({ testTimeout: 20000 });

afterEach(() => localStorage.clear());

const accessPath = '/access?project=homelab';
const rolesPath = `${accessPath}&tab=roles`;
const rolePath = (slug: string) => `/access/roles/${slug}?project=homelab`;
const rolesApi = '/api/v1/projects/homelab/roles';

/**
 * A rule for a subject Hearthkey has never heard of, written exactly as an
 * import would leave it. Its key order is part of what the test pins.
 */
const importedRule = {
  subject: 'certificate-authorities',
  action: ['read', 'sign'],
  note: 'came from the old server',
} as unknown as Rule;

const operator: FakeRole = {
  slug: 'jellyfin-operator',
  name: 'Jellyfin operator',
  description: 'Runs the media stack outside production.',
  permissions: [
    {
      subject: 'secrets',
      action: ['describeSecret', 'readValue'],
      conditions: {
        environment: { $in: ['dev', 'staging'] },
        secretPath: { $glob: '/jellyfin/**' },
      },
    },
    { subject: 'secrets', inverted: true, action: ['readValue'] },
    { subject: 'member', action: ['read', 'grant-privileges'] },
    importedRule,
  ],
  assignedTo: [
    { membershipId: 'm1', kind: 'user', name: 'Dana Okafor' },
    { membershipId: 'm2', kind: 'identity', name: 'jellyfin', endsAt: '2026-09-19T10:00:00.000Z' },
  ],
};

const folderPaths = ['/', '/jellyfin', '/jellyfin/db', '/jellyfin/plugins', '/billing'];

const withRoles = (extra: FakeApiOptions = {}) =>
  fakeApi({
    signedIn: true,
    roles: [...builtInRoles(), operator],
    folderPaths,
    ...extra,
  });

/** A caller who may read roles but not write them. */
const readerPermissions: Rule[] = [
  { subject: 'secrets', action: ['describeSecret', 'readValue'] },
  { subject: 'environments', action: ['read'] },
  { subject: 'role', action: ['read'] },
];

async function openEditor(api = withRoles(), slug = 'jellyfin-operator') {
  const app = renderApp(api, rolePath(slug));
  await screen.findByRole('heading', { level: 1 });
  return { api, app, user: userEvent.setup() };
}

/** The rule cards, and nothing else the page happens to list. */
const ruleCards = () =>
  within(screen.getByRole('list', { name: 'Rules' })).getAllByRole('listitem');

/**
 * Base UI's checkbox, switch and radio are spans, so "disabled" reaches the
 * accessibility tree as aria-disabled rather than as the HTML attribute.
 */
const expectLocked = (el: HTMLElement) => expect(el).toHaveAttribute('aria-disabled', 'true');

/** The Roles tab, open, with its table on screen. */
async function openRoles(api = withRoles()) {
  const app = renderApp(api, rolesPath);
  await screen.findByRole('tab', { name: /Roles/, selected: true });
  return { api, app, user: userEvent.setup() };
}

/** A role's row in the table, found by the link its name is. */
const rowOf = (name: string) => screen.getByRole('link', { name }).closest('tr')!;

/** Opens a role's row menu and returns the menu. */
async function openMenu(user: ReturnType<typeof userEvent.setup>, name: string) {
  await user.click(screen.getByRole('button', { name: `Actions for ${name}` }));
  return screen.findByRole('menu');
}

describe('the Roles tab', () => {
  it('lists every role in one table, counting only the custom ones', async () => {
    await openRoles();
    for (const name of ['Admin', 'Developer', 'Viewer', 'No access']) {
      expect(within(rowOf(name)).getByText('Built-in')).toBeInTheDocument();
      expect(within(rowOf(name)).queryByText(/membership/)).not.toBeInTheDocument();
    }
    const custom = rowOf('Jellyfin operator');
    expect(within(custom).getByText('Custom')).toBeInTheDocument();
    expect(within(custom).getByText('2 memberships')).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Jellyfin operator' })).toHaveAttribute(
      'href',
      rolePath('jellyfin-operator'),
    );
  });

  it('opens a role in its editor from anywhere on its row', async () => {
    const { app, user } = await openRoles();
    await user.click(within(rowOf('Viewer')).getByText('viewer'));
    await waitFor(() => expect(app.location().href).toBe(rolePath('viewer')));
    expect(await screen.findByLabelText('Name')).toHaveValue('Viewer');
  });

  it('keeps the tab in the address, and the editor leads back to it', async () => {
    const app = renderApp(withRoles(), accessPath);
    const user = userEvent.setup();
    await user.click(await screen.findByRole('tab', { name: /Roles/ }));
    await waitFor(() =>
      expect(app.location().search).toEqual({ project: 'homelab', tab: 'roles' }),
    );
    await user.click(screen.getByRole('link', { name: 'Jellyfin operator' }));
    await screen.findByLabelText('Name');
    await user.click(screen.getByRole('button', { name: 'Access Control' }));
    await waitFor(() => expect(app.location().pathname).toBe('/access'));
    expect(app.location().search).toEqual({ project: 'homelab', tab: 'roles' });
    expect(await screen.findByRole('tab', { name: /Roles/, selected: true })).toBeInTheDocument();
  });

  it('offers Hide on every built-in but Admin, and leaves one the instance hides alone', async () => {
    const api = withRoles();
    const viewer = api.access.roles.find((r) => r.slug === 'viewer')!;
    viewer.hidden = true;
    viewer.hiddenBy = 'instance';
    const { user } = await openRoles(api);
    expect(within(rowOf('Viewer')).getByText('Hidden for the whole instance')).toBeInTheDocument();

    for (const [name, offered] of [
      ['Admin', false],
      ['Viewer', false],
      ['Developer', true],
      ['Jellyfin operator', false],
    ] as const) {
      const menu = await openMenu(user, name);
      expect(!!within(menu).queryByRole('menuitem', { name: /in this project/ })).toBe(offered);
      await user.keyboard('{Escape}');
      await waitFor(() => expect(screen.queryByRole('menu')).not.toBeInTheDocument());
    }
  });

  it('locks a role the organization hides, naming it, and lists its own roles read-only', async () => {
    const acme = { id: 'o1', slug: 'acme', name: 'Acme' };
    const projects = defaultProjects();
    projects[0].organization = acme;
    const api = withRoles({ projects });
    const member = api.access.roles.find((r) => r.slug === 'member')!;
    member.hidden = true;
    member.hiddenBy = 'organization';
    api.access.roles.push({
      slug: 'platform-reader',
      name: 'Platform reader',
      permissions: [],
      organization: acme,
    });
    const { user } = await openRoles(api);
    const developer = await waitFor(() => rowOf('Developer'));
    expect(developer).toHaveTextContent('Hidden by Acme');
    let menu = await openMenu(user, 'Developer');
    expect(within(menu).queryByRole('menuitem', { name: /in this project/ })).toBeNull();
    await user.keyboard('{Escape}');
    await waitFor(() => expect(screen.queryByRole('menu')).not.toBeInTheDocument());

    expect(rowOf('Platform reader')).toHaveTextContent('From Acme');
    menu = await openMenu(user, 'Platform reader');
    expect(within(menu).queryByRole('menuitem', { name: 'Delete' })).toBeNull();
    expect(
      within(menu).getByRole('menuitem', { name: 'Duplicate as custom role' }),
    ).toBeInTheDocument();
  });

  it('hides a built-in role with one PATCH, and shows it again', async () => {
    const { api, user } = await openRoles();
    let menu = await openMenu(user, 'Developer');
    await user.click(within(menu).getByRole('menuitem', { name: 'Hide in this project' }));
    await waitFor(() => expect(api.find('PATCH', `${rolesApi}/member`)).toHaveLength(1));
    expect(api.find('PATCH', `${rolesApi}/member`)[0].body).toEqual({ hidden: true });
    expect(
      await within(rowOf('Developer')).findByText('Hidden in this project'),
    ).toBeInTheDocument();

    menu = await openMenu(user, 'Developer');
    await user.click(within(menu).getByRole('menuitem', { name: 'Show in this project' }));
    await waitFor(() => expect(api.find('PATCH', `${rolesApi}/member`)).toHaveLength(2));
    expect(api.find('PATCH', `${rolesApi}/member`)[1].body).toEqual({ hidden: false });
  });

  it('narrows the table by name or slug', async () => {
    const { user } = await openRoles();
    await user.type(screen.getByRole('searchbox', { name: 'Search roles' }), 'jellyfin');
    await waitFor(() =>
      expect(screen.queryByRole('link', { name: 'Viewer' })).not.toBeInTheDocument(),
    );
    expect(screen.getByRole('link', { name: 'Jellyfin operator' })).toBeInTheDocument();
    await user.clear(screen.getByRole('searchbox', { name: 'Search roles' }));
    await user.type(screen.getByRole('searchbox', { name: 'Search roles' }), 'nothing-here');
    expect(await screen.findByText('No role matches.')).toBeInTheDocument();
  });

  it('leaves out every control a reader may not use', async () => {
    await openRoles(withRoles({ permissions: readerPermissions }));
    expect(screen.queryByRole('button', { name: 'New role' })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /^Actions for/ })).not.toBeInTheDocument();
  });

  it('opens Access Control on the Roles tab for someone who may only read roles', async () => {
    await openRoles(withRoles({ permissions: readerPermissions }));
    expect(screen.getAllByRole('tab').map((t) => t.textContent)).toEqual(['Roles5']);
  });

  it('sends someone who may read none of its tabs back to the project', async () => {
    const api = withRoles({
      permissions: [{ subject: 'secrets', action: ['describeSecret', 'readValue'] }],
    });
    const app = renderApp(api, rolesPath);
    await waitFor(() => expect(app.location().href).toBe(secretsPath()));
  });

  it('creates a custom role and opens its editor', async () => {
    const { api, app, user } = await openRoles();
    await user.click(screen.getByRole('button', { name: 'New role' }));
    const dialog = await screen.findByRole('dialog');
    await user.type(within(dialog).getByLabelText('Name'), 'Media reader');
    expect(within(dialog).getByLabelText(/Slug/)).toHaveValue('media-reader');
    await user.click(within(dialog).getByRole('button', { name: 'Create role' }));
    await waitFor(() => expect(app.location().href).toBe(rolePath('media-reader')));
    expect(api.find('POST', rolesApi)[0].body).toMatchObject({
      name: 'Media reader',
      slug: 'media-reader',
      permissions: [],
    });
  });

  it('duplicates a built-in role with its rules', async () => {
    const { api, app, user } = await openRoles();
    const menu = await openMenu(user, 'Viewer');
    await user.click(within(menu).getByRole('menuitem', { name: 'Duplicate as custom role' }));
    const dialog = await screen.findByRole('dialog');
    expect(within(dialog).getByLabelText('Name')).toHaveValue('Viewer');
    fireEvent.change(within(dialog).getByLabelText(/Slug/), { target: { value: 'our-viewer' } });
    await user.click(within(dialog).getByRole('button', { name: 'Create role' }));
    await waitFor(() => expect(app.location().href).toBe(rolePath('our-viewer')));
    const body = api.find('POST', rolesApi)[0].body as { permissions: Rule[] };
    expect(body.permissions).toEqual(builtInRoles().find((r) => r.slug === 'viewer')!.permissions);
  });

  it('refuses to delete a role that is still assigned, and says how many hold it', async () => {
    const { user } = await openRoles();
    const menu = await openMenu(user, 'Jellyfin operator');
    await user.click(within(menu).getByRole('menuitem', { name: 'Delete' }));
    const dialog = await screen.findByRole('alertdialog');
    await user.click(within(dialog).getByRole('button', { name: 'Delete' }));
    expect(
      await screen.findByText('This role cannot be deleted while 2 memberships hold it.'),
    ).toBeInTheDocument();
  });

  it('shows the default error screen when the role list fails to load', async () => {
    const api = withRoles();
    api.fails('GET', rolesApi, 403, 'permission_denied');
    renderApp(api, rolesPath);

    expect(await screen.findByRole('alert')).toHaveTextContent('You are not allowed to do that.');
    expect(screen.getByRole('button', { name: 'Try again' })).toBeInTheDocument();
  });
});

describe('the role editor', () => {
  it('shows the default error screen when the role fails to load', async () => {
    const api = withRoles();
    api.fails('GET', `${rolesApi}/jellyfin-operator`, 403, 'permission_denied');
    renderApp(api, rolePath('jellyfin-operator'));

    expect(await screen.findByRole('alert')).toHaveTextContent('You are not allowed to do that.');
    expect(screen.getByRole('button', { name: 'Try again' })).toBeInTheDocument();
  });

  it('shows one card per rule, with its actions and conditions', async () => {
    await openEditor();
    expect(screen.getByLabelText('Name')).toHaveValue('Jellyfin operator');
    expect(screen.getByLabelText('Slug')).toHaveValue('jellyfin-operator');
    expect(screen.getByRole('tab', { name: /Rules/ })).toHaveTextContent('4');

    const cards = ruleCards();
    expect(cards).toHaveLength(4);
    expect(within(cards[0]).getByRole('checkbox', { name: 'Read value' })).toBeChecked();
    expect(within(cards[0]).getByRole('checkbox', { name: 'Create' })).not.toBeChecked();
    expect(within(cards[0]).getByRole('textbox', { name: /Path/ })).toHaveValue('/jellyfin/**');
  });

  it('tells a forbid card apart without relying on colour', async () => {
    await openEditor();
    const forbid = ruleCards().find((c) => c.dataset.effect === 'forbid')!;
    expect(forbid.className).toContain('border-dashed');
    expect(
      within(forbid).getByText('A forbid rule always wins, whatever other roles the person has.'),
    ).toBeInTheDocument();
    expect(within(forbid).getByRole('radio', { name: 'Forbid' })).toBeChecked();
  });

  it('warns in plain words when a rule grants privileges', async () => {
    await openEditor();
    const banner = screen.getByRole('alert');
    expect(banner).toHaveTextContent(/That makes them administrators of it\./);
  });

  it('lists the folders a path glob matches right now', async () => {
    const api = withRoles();
    await openEditor(api);
    expect(await screen.findByText(/Matches 3 folders now/, { exact: false })).toHaveTextContent(
      '/jellyfin, /jellyfin/db, /jellyfin/plugins',
    );
    // The tree is the project's, so one read covers every environment.
    const reads = api.find('GET', '/api/v1/projects/homelab/folders');
    expect(reads).toHaveLength(1);
    expect(reads[0].query.get('recursive')).toBe('true');
    expect(api.calls.some((c) => /\/environments\/[^/]+\/folders/.test(c.path))).toBe(false);
  });

  it('narrows a folder rule by its path alone, never by environment', async () => {
    const { user } = await openEditor();
    await user.click(screen.getByRole('tab', { name: 'JSON' }));
    const json = await screen.findByRole('textbox', { name: 'JSON' });
    fireEvent.change(json, {
      target: {
        value: JSON.stringify([
          { subject: 'secret-folders', action: ['read'], conditions: { secretPath: '/a' } },
        ]),
      },
    });
    await user.click(screen.getByRole('tab', { name: /Rules/ }));
    await waitFor(() => expect(ruleCards()).toHaveLength(1));
    const card = ruleCards()[0];
    expect(within(card).getByLabelText(/^Path/)).toBeInTheDocument();
    expect(within(card).queryByText('Environment')).not.toBeInTheDocument();
  });

  it('shows an unknown subject as it was written, and never as fields', async () => {
    await openEditor();
    const card = ruleCards().find((c) => within(c).queryByText('Not used by Hearthkey yet'))!;
    expect(within(card).getByText('certificate-authorities')).toBeInTheDocument();
    expect(within(card).queryByRole('checkbox')).not.toBeInTheDocument();
  });

  it('shows the same document on the Rules tab and the JSON tab', async () => {
    const { user } = await openEditor();
    await user.click(within(ruleCards()[0]).getByRole('checkbox', { name: 'Create' }));
    await user.click(screen.getByRole('tab', { name: 'JSON' }));
    const json = await screen.findByRole('textbox', { name: 'JSON' });
    const document = JSON.parse((json as HTMLTextAreaElement).value) as Rule[];
    expect(document[0].action).toEqual(['describeSecret', 'readValue', 'create']);
    expect(document).toHaveLength(4);
  });

  it('shows what the JSON tab was given back on the Rules tab', async () => {
    const { user } = await openEditor();
    await user.click(screen.getByRole('tab', { name: 'JSON' }));
    const json = await screen.findByRole('textbox', { name: 'JSON' });
    fireEvent.change(json, {
      value: undefined,
      target: { value: JSON.stringify([{ subject: 'environments', action: ['create'] }], null, 2) },
    });
    await user.click(screen.getByRole('tab', { name: /Rules/ }));
    await waitFor(() => expect(ruleCards()).toHaveLength(1));
    expect(within(ruleCards()[0]).getByRole('checkbox', { name: 'Create' })).toBeChecked();
  });

  it('keeps the caller on the JSON tab while the text does not parse', async () => {
    const { user } = await openEditor();
    await user.click(screen.getByRole('tab', { name: 'JSON' }));
    const json = await screen.findByRole('textbox', { name: 'JSON' });
    fireEvent.change(json, { target: { value: '[{' } });
    expect(
      await screen.findByText('That is not valid JSON, so the rules cannot be shown yet.'),
    ).toBeInTheDocument();
    await user.click(screen.getByRole('tab', { name: /Rules/ }));
    expect(screen.getByRole('tab', { name: 'JSON' })).toHaveAttribute('aria-selected', 'true');
  });

  it('saves a rule it does not understand back byte for byte', async () => {
    const { api, user } = await openEditor();
    await user.click(within(ruleCards()[0]).getByRole('checkbox', { name: 'Create' }));
    await user.click(screen.getByRole('button', { name: 'Save role' }));
    await waitFor(() => expect(api.find('PATCH', `${rolesApi}/jellyfin-operator`)).toHaveLength(1));
    const body = api.find('PATCH', `${rolesApi}/jellyfin-operator`)[0].body as {
      permissions: Rule[];
    };
    expect(JSON.stringify(body.permissions[3])).toBe(JSON.stringify(importedRule));
  });

  it('points at the rule the server refused', async () => {
    const { user } = await openEditor();
    await user.click(screen.getByRole('tab', { name: 'JSON' }));
    fireEvent.change(await screen.findByRole('textbox', { name: 'JSON' }), {
      target: {
        value: JSON.stringify([
          { subject: 'secrets', action: ['readValue'] },
          { subject: 'secrets', action: ['readValue'], conditions: { environment: { $re: 'x' } } },
        ]),
      },
    });
    await user.click(screen.getByRole('tab', { name: /Rules/ }));
    await user.click(screen.getByRole('button', { name: 'Save role' }));
    expect(
      await within(ruleCards()[1]).findByText('Rule 2 is not valid (unknown_operator).'),
    ).toBeInTheDocument();
  });

  it('adds and removes a rule, and refuses to save one with nothing ticked', async () => {
    const { user } = await openEditor();
    await user.click(screen.getByRole('button', { name: 'Add rule' }));
    await waitFor(() => expect(ruleCards()).toHaveLength(5));
    expect(screen.getByRole('button', { name: 'Save role' })).toBeDisabled();
    await user.click(screen.getByRole('button', { name: 'Remove rule 5' }));
    await waitFor(() => expect(ruleCards()).toHaveLength(4));
  });

  it('discards everything back to what the server holds', async () => {
    const { user } = await openEditor();
    const name = screen.getByLabelText('Name');
    fireEvent.change(name, { target: { value: 'Something else' } });
    await user.click(screen.getByRole('button', { name: 'Discard' }));
    await waitFor(() => expect(name).toHaveValue('Jellyfin operator'));
  });

  it('opens a built-in role read-only, with a way to start a custom one from it', async () => {
    const { user } = await openEditor(withRoles(), 'viewer');
    expect(screen.getByLabelText('Name')).toBeDisabled();
    expect(screen.queryByRole('button', { name: 'Save role' })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Add rule' })).not.toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Duplicate as custom role' }));
    expect(await screen.findByRole('dialog')).toBeInTheDocument();
  });

  it("opens an organization's role read-only, naming the organization", async () => {
    const acme = { id: 'o1', slug: 'acme', name: 'Acme' };
    const api = withRoles();
    api.access.roles.push({
      slug: 'platform-reader',
      name: 'Platform reader',
      permissions: [],
      organization: acme,
    });
    await openEditor(api, 'platform-reader');
    expect(screen.getByLabelText('Name')).toBeDisabled();
    expect(screen.queryByRole('button', { name: 'Save role' })).not.toBeInTheDocument();
    expect(screen.getByText(/read-only here; change it in the organization/)).toHaveTextContent(
      'This role belongs to the organization Acme',
    );
    expect(screen.getByRole('button', { name: 'Duplicate as custom role' })).toBeInTheDocument();
  });

  it('gives a built-in role no count on its Assigned to tab', async () => {
    await openEditor(withRoles(), 'viewer');
    expect(screen.getByRole('tab', { name: /Assigned to/ }).textContent).toBe('Assigned to');
  });

  it('lists who holds the role, marking a temporary assignment', async () => {
    const { user } = await openEditor();
    expect(screen.getByRole('tab', { name: /Assigned to/ }).textContent).toBe('Assigned to2');
    await user.click(screen.getByRole('tab', { name: /Assigned to/ }));
    expect(await screen.findByText('Dana Okafor')).toBeInTheDocument();
    const row = screen.getByText('jellyfin').closest('tr')!;
    expect(within(row).getByText('Identity')).toBeInTheDocument();
  });

  it('offers no editing at all to a reader', async () => {
    await openEditor(withRoles({ permissions: readerPermissions }));
    expect(screen.queryByRole('button', { name: 'Save role' })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Discard' })).not.toBeInTheDocument();
    expectLocked(screen.getAllByRole('checkbox')[0]);
  });
});

describe('the role editor, in the address', () => {
  const selected = (name: string | RegExp) =>
    expect(screen.getByRole('tab', { name })).toHaveAttribute('aria-selected', 'true');

  it('keeps the open tab as `view`, a new entry each, and Back returns', async () => {
    renderAppInBrowser(withRoles(), rolePath('jellyfin-operator'));
    await screen.findByRole('heading', { level: 1 });
    const user = userEvent.setup();
    selected(/Rules/);
    expect(addressParams().has('view')).toBe(false);
    const entries = window.history.length;

    await user.click(screen.getByRole('tab', { name: 'JSON' }));
    await screen.findByRole('textbox', { name: 'JSON' });
    expect(addressParams().get('view')).toBe('json');
    expect(window.history.length).toBe(entries + 1);

    await historyGo(-1);
    await waitFor(() => selected(/Rules/));
    expect(addressParams().has('view')).toBe(false);
    await historyGo(1);
    await waitFor(() => selected('JSON'));
  });

  it('opens on the view the address names, and on the rules for one it does not know', async () => {
    const api = withRoles();
    let app = renderApp(api, `${rolePath('jellyfin-operator')}&view=json`);
    const json = await screen.findByRole('textbox', { name: 'JSON' });
    expect(JSON.parse((json as HTMLTextAreaElement).value)).toHaveLength(4);
    app.unmount();

    app = renderApp(api, `${rolePath('jellyfin-operator')}&view=assigned`);
    expect(await screen.findByText('Dana Okafor')).toBeInTheDocument();
    app.unmount();

    renderApp(api, `${rolePath('jellyfin-operator')}&view=yaml`);
    await screen.findByRole('heading', { level: 1 });
    selected(/Rules/);
  });

  it('leaves text that does not parse behind when Back leaves the JSON tab', async () => {
    renderAppInBrowser(withRoles(), rolePath('jellyfin-operator'));
    await screen.findByRole('heading', { level: 1 });
    const user = userEvent.setup();
    await user.click(screen.getByRole('tab', { name: 'JSON' }));
    fireEvent.change(await screen.findByRole('textbox', { name: 'JSON' }), {
      target: { value: '[{' },
    });
    await screen.findByText('That is not valid JSON, so the rules cannot be shown yet.');

    await historyGo(-1);
    await waitFor(() => selected(/Rules/));
    // The rules it last parsed, and nothing holding the save back.
    expect(ruleCards()).toHaveLength(4);
    expect(
      screen.queryByText('That is not valid JSON, so the rules cannot be shown yet.'),
    ).not.toBeInTheDocument();
  });
});

/**
 * Under en-XA every letter the catalogue owns is accented, so an English
 * sentence still on screen is one that never reached `messages/en.json`. The
 * scan covers the prose props too (aria-label, placeholder, title), which the
 * lint rule cannot see.
 */
const roleSentences = Object.entries(en)
  .filter(([key]) => key.startsWith('roles_') || key.startsWith('error_role'))
  .flatMap(([, message]) =>
    typeof message === 'string'
      ? message.split(/\{[^}]*\}|<[^>]*>/)
      : (message as { match: Record<string, string> }[]).flatMap((variant) =>
          Object.values(variant.match).flatMap((text) => text.split(/\{[^}]*\}|<[^>]*>/)),
        ),
  )
  .map((s) => s.trim())
  .filter((s) => s.length >= 12 && s.includes(' '));

function expectNoEnglish() {
  const props = [...document.body.querySelectorAll('[aria-label],[placeholder],[title]')].flatMap(
    (el) => ['aria-label', 'placeholder', 'title'].map((name) => el.getAttribute(name) ?? ''),
  );
  const text = [document.body.textContent ?? '', ...props].join('\n');
  // A page that shows no bracketed message rendered nothing and would pass
  // the real check for the wrong reason.
  expect(text).toMatch(/\[[^\]]*[À-ӿ]/);
  expect(roleSentences.filter((sentence) => text.includes(sentence))).toEqual([]);
}

describe('under the pseudolocale', () => {
  beforeAll(() => overwriteGetLocale(() => 'en-XA'));
  afterAll(() => overwriteGetLocale(() => 'en'));

  it('renders the Roles tab from the catalogue', async () => {
    renderApp(withRoles(), rolesPath);
    await screen.findByRole('heading', { level: 1 });
    await screen.findByRole('table');
    expectNoEnglish();
  });

  it('renders the role editor from the catalogue', async () => {
    renderApp(withRoles(), rolePath('jellyfin-operator'));
    await screen.findByRole('heading', { level: 1 });
    const user = userEvent.setup();
    await user.click(screen.getAllByRole('tab')[2]);
    await screen.findByRole('table');
    expectNoEnglish();
  });
});
